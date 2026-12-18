// Package heroimage は、工程表の「ヒーロー画像」の URL の画像を、Cloud Storage に取り込み、その公開 URL を返す。
//
// 工程表に書かれた URL は、利用者に直接は送らない。取得して検査し、描き直した画像だけを、
// このアプリのバケットから配る。取り込みは URL ごとに 1 回で、URL 全体のハッシュをキーにする。
package heroimage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/application/port"
)

const publicBase = "https://storage.googleapis.com/"

// objectStore は、Cloud Storage への最小限の窓口。テストでは偽物に差し替える。
type objectStore interface {
	exists(ctx context.Context, name string) (bool, error)
	put(ctx context.Context, name, contentType string, data []byte) error
}

// Config は Store の設定。
type Config struct {
	// Bucket は、取り込んだ画像を置く、公開のバケット。
	Bucket string
	Logger *slog.Logger
}

// Store は port.HeroImages の実装。
type Store struct {
	objects objectStore
	fetch   *fetcher
	bucket  string
	logger  *slog.Logger
}

var _ port.HeroImages = (*Store)(nil)

// New は、Cloud Storage(Application Default Credentials)を使う Store を作る。
func New(ctx context.Context, cfg Config) (*Store, error) {
	objects, err := newGCS(ctx, cfg.Bucket)
	if err != nil {
		return nil, err
	}
	return newStore(objects, newFetcher(isPublic, nil), cfg.Bucket, cfg.Logger), nil
}

func newStore(objects objectStore, f *fetcher, bucket string, logger *slog.Logger) *Store {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Store{objects: objects, fetch: f, bucket: bucket, logger: logger}
}

// keys は、元の URL から、画像と、受け付けなかった記録のオブジェクト名を作る。
// 前後の空白だけを除き、URL 全体(スキーム・ホスト・パス・クエリ)をハッシュにする。
func keys(src string) (imageName, rejectedName string) {
	sum := sha256.Sum256([]byte(strings.TrimSpace(src)))
	h := hex.EncodeToString(sum[:])
	return "hero/" + h + ".jpg", "rejected/" + h
}

// URL は、取り込み済みなら公開 URL を、まだなら空文字列を返す。
func (s *Store) URL(ctx context.Context, src string) (string, error) {
	name, _ := keys(src)
	ok, err := s.objects.exists(ctx, name)
	if err != nil || !ok {
		return "", err
	}
	return publicBase + s.bucket + "/" + name, nil
}

// Prepare は、まだ取り込んでいなければ、画像を取得して取り込む。
// 受け付けない画像(https でない、画像でない、内部のアドレスなど)は記録し、次からは取りに行かない。
// 一時的な失敗(タイムアウト、相手の 5xx)は記録せず、次の実行でやり直す。
func (s *Store) Prepare(ctx context.Context, src string) error {
	name, rejectedName := keys(src)
	for _, n := range []string{name, rejectedName} {
		ok, err := s.objects.exists(ctx, n)
		if err != nil {
			return fmt.Errorf("取り込み済みかの確認: %w", err)
		}
		if ok {
			return nil
		}
	}
	data, err := s.fetch.fetch(ctx, src)
	if errors.Is(err, errRejected) {
		if perr := s.objects.put(ctx, rejectedName, "text/plain; charset=utf-8", []byte(err.Error())); perr != nil {
			return errors.Join(err, fmt.Errorf("受け付けなかった記録の保存: %w", perr))
		}
		return err
	}
	if err != nil {
		return err
	}
	if err := s.objects.put(ctx, name, "image/jpeg", data); err != nil {
		return fmt.Errorf("画像の保存: %w", err)
	}
	s.logger.Info("ヒーロー画像を取り込んだ", slog.String("object", name), slog.Int("bytes", len(data)))
	return nil
}

// allowAll は、テストで、手元のサーバ(127.0.0.1)に接続するためのもの。
func allowAll(netip.Addr) bool { return true }
