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
	Lead    program.LeadTime
	Logger  *slog.Logger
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
			if err := u.notify(ctx, p, t, now); err != nil {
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
func (u *UseCase) notify(ctx context.Context, p *program.Program, t Target, now time.Time) error {
	if err := t.Notifier.Notify(ctx, notice.NewStartingSoon(p)); err != nil {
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
