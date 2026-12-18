// Package port は、ユースケースが外部サービスを使うためのインターフェースを定義する。
package port

import (
	"context"
	"time"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
)

// Notifier は通知を送る。
type Notifier interface {
	Notify(ctx context.Context, n notice.Notice) error
}

// HeroImages は、工程表に書かれた画像の URL を、利用者に送ってよい画像に取り込み、その URL を返す。
// 工程表の URL は、利用者に直接は送らない。
type HeroImages interface {
	// Prepare は、src の画像を、まだ取り込んでいなければ取り込む。
	Prepare(ctx context.Context, src string) error
	// URL は、src を取り込み済みなら、送ってよい URL を、まだなら空文字列を返す。
	URL(ctx context.Context, src string) (string, error)
}

// Clock は現在時刻を返す。
type Clock interface {
	Now() time.Time
}
