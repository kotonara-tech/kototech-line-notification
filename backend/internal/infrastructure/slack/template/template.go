// Package template は、通知の文面(Slack に送るメッセージ)を、種類ごとのテンプレートで作る。
//
// 文面の正本は docs/catalog。このパッケージのテンプレートとの食い違いは、テストが見つける。
// LINE 用(infrastructure/line/template)と分けているのは、送る形式と、エスケープの決まりが違うため。
package template

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	texttemplate "text/template"

	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
)

// ErrUnknownKind は、テンプレートが登録されていない通知の種類。
var ErrUnknownKind = errors.New("テンプレートがない通知の種類")

// Message は、chat.postMessage に送るメッセージの内容(送信先の channel を除く JSON のオブジェクト)。
type Message map[string]json.RawMessage

type renderer func(n notice.Notice) (Message, error)

// renderers は、通知の種類ごとの描画。種類を足したら、ここに登録する。
var renderers = map[notice.Kind]renderer{
	notice.KindStartingSoon: renderStartingSoon,
}

// Render は、通知を、Slack に送るメッセージにする。
func Render(n notice.Notice) (Message, error) {
	r, ok := renderers[n.Kind]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, n.Kind)
	}
	if n.Program == nil {
		return nil, fmt.Errorf("通知 %q に、元のプログラムがない", n.Kind)
	}
	return r(n)
}

// escaper は、Slack の制御文字を置き換える。工程表の値に <!channel> などが入っていても、
// 全員へのメンションやリンクとして解釈されないようにする。mrkdwn と text に入れる値に使う。
var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// 見出し(header)の上限は 150 文字。
const maxHeader = 150

// truncate は、文字数(rune)で切り詰める。
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

var funcs = texttemplate.FuncMap{
	"json": func(v any) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	},
}

func newTemplate(name, text string) *texttemplate.Template {
	return texttemplate.Must(texttemplate.New(name).Funcs(funcs).Option("missingkey=error").Parse(text))
}

// renderJSON は、テンプレートに値を当てはめ、JSON のオブジェクトとして読めることを確かめる。
func renderJSON(t *texttemplate.Template, data any) (Message, error) {
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("テンプレート %q の描画: %w", t.Name(), err)
	}
	var m Message
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		return nil, fmt.Errorf("テンプレート %q の出力が JSON として読めない: %w", t.Name(), err)
	}
	return m, nil
}
