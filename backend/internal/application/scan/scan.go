// Package scan は、工程表を読み、開始間近のプログラムを通知するユースケース。
package scan

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/application/port"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/program"
)

// Target は、1 つの配信先と、そこへ送る手段。
type Target struct {
	Destination program.Destination
	Notifier    port.Notifier
}

// UseCase は scan のユースケース。
type UseCase struct {
	Programs program.Repository
	// Targets は配信先。1 つの通知を、すべての配信先へ送る(1:n)。
	Targets []Target
	Clock   port.Clock
	// Images は、ヒーロー画像の取り込み。nil なら取り込まず、常に既定の画像を使う。
	Images port.HeroImages
	// FallbackImageURL は、取り込んだ画像がないときに使う画像の URL。
	FallbackImageURL string
	// DetailURL は、通知の「詳細を見る」のリンク先。
	DetailURL string
	Lead      program.LeadTime
	Logger    *slog.Logger
}

// Execute は工程表を 1 回スキャンして、通知すべきプログラムを、すべての配信先へ通知する。
// 1 件の失敗で全体を止めず、ほかの配信先・ほかのプログラムへの通知は続ける。失敗は最後にまとめて返す。
func (u *UseCase) Execute(ctx context.Context) error {
	logger := u.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	now := u.Clock.Now()
	programs, err := u.Programs.ListAll(ctx)
	if err != nil {
		return fmt.Errorf("工程表の取得: %w", err)
	}
	// 開始が早い順に処理する(結果を決定的にするため)
	slices.SortStableFunc(programs, func(a, b *program.Program) int {
		return a.StartAt().Compare(b.StartAt())
	})
	u.prepareImages(ctx, programs, now, logger)

	var errs []error
	notified := 0
scan:
	for _, p := range programs {
		for _, t := range u.Targets {
			if err := ctx.Err(); err != nil {
				errs = append(errs, fmt.Errorf("中断: %w", err))
				break scan
			}
			if !p.IsDueForNotice(t.Destination, now, u.Lead) {
				continue
			}
			if err := u.notify(ctx, p, t, now, logger); err != nil {
				errs = append(errs, fmt.Errorf("プログラム %q の %s への通知: %w", p.Name(), t.Destination, err))
				continue
			}
			notified++
			logger.Info("通知した",
				slog.String("destination", string(t.Destination)),
				slog.String("program_id", string(p.ID())),
				slog.String("program", p.Name()),
				slog.Time("start_at", p.StartAt()),
			)
		}
	}

	// notified と failed は、プログラム × 配信先の数
	logger.Info("スキャン完了",
		slog.Int("programs", len(programs)),
		slog.Int("targets", len(u.Targets)),
		slog.Int("notified", notified),
		slog.Int("failed", len(errs)),
	)
	return errors.Join(errs...)
}

// notify は 1 つの配信先へ送信し、その配信先の通知済みを保存する。
// 送信後に保存へ失敗したとき、LINE は、次回の送信が同じキーの重複として扱われ、二重送信にならない。
// Slack には同じ仕組みがないため、次回の実行で、もう一度送られることがある。
func (u *UseCase) notify(ctx context.Context, p *program.Program, t Target, now time.Time, logger *slog.Logger) error {
	n := notice.NewStartingSoon(p)
	n.HeroImageURL = u.imageURL(ctx, p.HeroImage(), logger)
	n.DetailURL = u.DetailURL
	if err := t.Notifier.Notify(ctx, n); err != nil {
		return fmt.Errorf("送信: %w", err)
	}
	if err := p.MarkNotified(t.Destination, now); err != nil {
		return fmt.Errorf("通知済みにする: %w", err)
	}
	if err := u.Programs.Save(ctx, p, t.Destination); err != nil {
		return fmt.Errorf("通知済みの保存(送信は済んでいる): %w", err)
	}
	return nil
}

const (
	// prepareWindow は、画像を前もって取り込む範囲(開始までの時間)。
	prepareWindow = 24 * time.Hour
	// maxPrepare は、1 回の実行で取り込む画像の数の上限。
	maxPrepare = 20
	// prepareBudget は、1 回の実行で、画像の取り込みに使う時間の上限(Job のタイムアウトは 300 秒)。
	prepareBudget = 60 * time.Second
)

// prepareImages は、これから通知するプログラムの画像と、既定の画像を、前もって取り込む。
// 取り込みに失敗しても、通知は止めない(既定の画像で送る)。
func (u *UseCase) prepareImages(ctx context.Context, programs []*program.Program, now time.Time, logger *slog.Logger) {
	if u.Images == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, prepareBudget)
	defer cancel()

	sources := []string{u.FallbackImageURL}
	for _, p := range programs {
		if p.HeroImage() == "" || !p.StartAt().After(now) || p.StartAt().Sub(now) > prepareWindow {
			continue
		}
		if !slices.Contains(sources, p.HeroImage()) {
			sources = append(sources, p.HeroImage())
		}
	}
	for i, src := range sources {
		if src == "" {
			continue
		}
		if i >= maxPrepare || ctx.Err() != nil {
			logger.Warn("画像の取り込みを、次の実行に回した", slog.Int("remaining", len(sources)-i))
			return
		}
		if err := u.Images.Prepare(ctx, src); err != nil {
			// URL は、工程表に書かれた外部の値のため、ログには出す(運用者が直せるように)
			logger.Warn("ヒーロー画像を取り込めなかった。既定の画像で送る", slog.String("url", src), slog.String("error", err.Error()))
		}
	}
}

// imageURL は、通知に載せる画像の URL を決める。取り込んだ画像があればその URL、なければ既定の画像。
// 工程表に書かれた URL を、そのまま返すことはない。
func (u *UseCase) imageURL(ctx context.Context, src string, logger *slog.Logger) string {
	if u.Images == nil {
		return u.FallbackImageURL
	}
	for _, s := range []string{src, u.FallbackImageURL} {
		if s == "" {
			continue
		}
		url, err := u.Images.URL(ctx, s)
		if err != nil {
			logger.Warn("取り込んだ画像を確かめられない", slog.String("error", err.Error()))
			continue
		}
		if url != "" {
			return url
		}
	}
	return u.FallbackImageURL
}
