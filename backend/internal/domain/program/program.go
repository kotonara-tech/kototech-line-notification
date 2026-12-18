// Package program は、イベント内の 1 つの進行単位(プログラム)に関するビジネスルールを持つ。
// 標準ライブラリのみに依存し、外部サービスの事情を知らない。
package program

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

var (
	// ErrAlreadyNotified は、通知済みのプログラムを再度通知済みにしようとしたときのエラー。
	ErrAlreadyNotified = errors.New("すでに通知済み")
	// ErrNotFound は、保存対象のプログラムが見つからないときのエラー。
	ErrNotFound = errors.New("プログラムが見つからない")
)

// ID はプログラムの識別子。開始日時・名前・場所から決まるため、同じ内容なら同じ ID になる。
type ID string

// NewID は、プログラムの内容から安定した ID を作る。
// 行の位置に依存させないのは、工程表の行が挿入・並べ替えされても同一視できるようにするため。
// イベント名を含めるのは、複数のイベントを 1 つの工程表で扱うとき、別イベントの同名・同時刻・同場所の
// プログラムが、同じ ID(同じ LINE のリトライキー)になって落ちるのを防ぐため。
func NewID(startAt time.Time, eventName, name, location string) ID {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		startAt.UTC().Format(time.RFC3339),
		strings.TrimSpace(eventName),
		strings.TrimSpace(name),
		strings.TrimSpace(location),
	}, "\x00")))
	return ID(hex.EncodeToString(sum[:16]))
}

// Destination は配信先。通知済みかどうかを、配信先ごとに分けて扱うための識別子で、
// 宛先の詳細(チャンネル ID やトークンなど)は持たない。
type Destination string

// 配信先の一覧。配信先を足したら、infrastructure/sheets に、通知済みを記録する列を足す。
const (
	DestinationLINE  Destination = "line"
	DestinationSlack Destination = "slack"
)

// ParseDestination は、名前から配信先を求める。前後の空白と、大文字・小文字の違いは無視する。
func ParseDestination(name string) (Destination, error) {
	switch d := Destination(strings.ToLower(strings.TrimSpace(name))); d {
	case DestinationLINE, DestinationSlack:
		return d, nil
	default:
		return "", fmt.Errorf("知らない配信先: %q(%s / %s のいずれか)", name, DestinationLINE, DestinationSlack)
	}
}

// LeadTime は、開始の何分前から通知するか。
type LeadTime time.Duration

// NewLeadTime は分から LeadTime を作る。
func NewLeadTime(minutes int) (LeadTime, error) {
	if minutes <= 0 {
		return 0, fmt.Errorf("リードタイムは 1 分以上にする: %d", minutes)
	}
	return LeadTime(time.Duration(minutes) * time.Minute), nil
}

// Duration は time.Duration として返す。
func (l LeadTime) Duration() time.Duration { return time.Duration(l) }

// Params は Program を作るための値。
type Params struct {
	ID            ID
	EventName     string
	Name          string
	Location      string
	StartAt       time.Time
	NotifyEnabled bool
	// HeroImage は、工程表に書かれた、通知に載せる画像の URL。空なら、既定の画像を使う。
	// 利用者に送ってよいかは、ドメインでは判断しない(取り込んだ画像だけを送る)。
	HeroImage string
	// Destinations は、このプログラムを通知する配信先。空なら、どこにも通知しない。
	Destinations []Destination
	// NotifiedAt は、配信先ごとの通知した日時。キーがなければ未通知。
	NotifiedAt map[Destination]time.Time
}

// Program はプログラム(集約ルート)。
type Program struct {
	id            ID
	eventName     string
	name          string
	location      string
	startAt       time.Time
	notifyEnabled bool
	destinations  []Destination
	heroImage     string
	notifiedAt    map[Destination]time.Time
}

// New は Program を作る。名前と開始時刻は必須。
func New(p Params) (*Program, error) {
	if strings.TrimSpace(p.Name) == "" {
		return nil, errors.New("プログラム名が空")
	}
	if p.StartAt.IsZero() {
		return nil, errors.New("開始時刻が未設定")
	}
	id := p.ID
	if id == "" {
		id = NewID(p.StartAt, p.EventName, p.Name, p.Location)
	}
	// 呼び出し側の map を共有しないよう、写しを持つ
	notifiedAt := make(map[Destination]time.Time, len(p.NotifiedAt))
	maps.Copy(notifiedAt, p.NotifiedAt)
	return &Program{
		id:            id,
		eventName:     strings.TrimSpace(p.EventName),
		name:          strings.TrimSpace(p.Name),
		location:      strings.TrimSpace(p.Location),
		startAt:       p.StartAt,
		notifyEnabled: p.NotifyEnabled,
		destinations:  slices.Clone(p.Destinations),
		heroImage:     strings.TrimSpace(p.HeroImage),
		notifiedAt:    notifiedAt,
	}, nil
}

// ID を返す。
func (p *Program) ID() ID { return p.id }

// EventName を返す。未設定なら空。
func (p *Program) EventName() string { return p.eventName }

// Name を返す。
func (p *Program) Name() string { return p.name }

// Location を返す。未設定なら空。
func (p *Program) Location() string { return p.location }

// HeroImage は、工程表に書かれた画像の URL を返す。未設定なら空。
func (p *Program) HeroImage() string { return p.heroImage }

// StartAt を返す。
func (p *Program) StartAt() time.Time { return p.startAt }

// SendsTo は、配信先 d が、このプログラムの配信先に含まれるかを返す。
func (p *Program) SendsTo(d Destination) bool { return slices.Contains(p.destinations, d) }

// NotifiedAt は、配信先 d へ通知した日時を返す。未通知なら ok が false。
func (p *Program) NotifiedAt(d Destination) (at time.Time, ok bool) {
	at, ok = p.notifiedAt[d]
	return at, ok
}

// IsNotified は、配信先 d へ通知済みかを返す。
func (p *Program) IsNotified(d Destination) bool {
	_, ok := p.notifiedAt[d]
	return ok
}

// IsDueForNotice は、配信先 d へ、いま通知すべきかを返す。
// 通知が有効で、d がこのプログラムの配信先に含まれ、d へ未通知で、開始まで lead 以内(ちょうど lead も含む)かつ開始前のとき true。
// 開始済みのプログラムは、遅れて気づいても通知しない。
// 時刻は引数で受け取る(テストで固定できるようにするため)。
func (p *Program) IsDueForNotice(d Destination, now time.Time, lead LeadTime) bool {
	if !p.notifyEnabled || !p.SendsTo(d) || p.IsNotified(d) {
		return false
	}
	untilStart := p.startAt.Sub(now)
	return untilStart > 0 && untilStart <= lead.Duration()
}

// MarkNotified は、配信先 d へ通知済みにする。すでに通知済みならエラー。
func (p *Program) MarkNotified(d Destination, at time.Time) error {
	if p.IsNotified(d) {
		return ErrAlreadyNotified
	}
	p.notifiedAt[d] = at
	return nil
}

// Repository はプログラムの保管先。実装は infrastructure に置く。
type Repository interface {
	// ListAll はすべてのプログラムを返す。
	ListAll(ctx context.Context) ([]*Program, error)
	// Save は、配信先 d へ通知済みの状態を保存する。ListAll で取得したプログラムだけを対象にする。
	Save(ctx context.Context, p *Program, d Destination) error
}
