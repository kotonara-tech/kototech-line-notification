// Package template は、通知の文面(Slack に送るメッセージ)を、種類ごとのテンプレートで作る。
//
// 文面の正本は docs/catalog。このパッケージのテンプレートとの食い違いは、テストが見つける。
// LINE 用(infrastructure/line/template)と分けているのは、送る形式と、エスケープの決まりが違うため。
package template

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	texttemplate "text/template"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
)

// ErrUnknownKind は、テンプレートが登録されていない通知の種類。
var ErrUnknownKind = errors.New("テンプレートがない通知の種類")

// Message は、chat.postMessage に送るメッセージの内容(送信先を除く)。
type Message struct {
	Text string `json:"text"`
	// Mrkdwn は、本文を Slack の装飾(*太字* など)として解釈するか。省略すると true になるため、常に送る。
	Mrkdwn bool `json:"mrkdwn"`
}

type renderer func(n notice.Notice) (Message, error)

// renderers は、通知の種類ごとの描画。種類を足したら、ここに登録する。
var renderers = map[notice.Kind]renderer{
	notice.KindStartingSoon: renderStartingSoon,
}

// Render は、通知を、Slack に送るメッセージにする。
func Render(n notice.Notice) (Message, error) {
	r, ok := renderers[n.Kind]
	if !ok {
		return Message{}, fmt.Errorf("%w: %q", ErrUnknownKind, n.Kind)
	}
	if n.Program == nil {
		return Message{}, fmt.Errorf("通知 %q に、元のプログラムがない", n.Kind)
	}
	return r(n)
}

// escaper は、Slack の制御文字を置き換える。工程表の値に <!channel> などが入っていても、
// 全員へのメンションやリンクとして解釈されないようにする。
var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func newTemplate(name, text string) *texttemplate.Template {
	return texttemplate.Must(texttemplate.New(name).Option("missingkey=error").Parse(text))
}

func execute(t *texttemplate.Template, data any) (string, error) {
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("テンプレート %q の描画: %w", t.Name(), err)
	}
	return buf.String(), nil
}
