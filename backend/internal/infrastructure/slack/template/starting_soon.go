package template

import (
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
)

// startingSoonText は、プログラムがまもなく始まることを伝えるメッセージのテンプレート。
// 正本は docs/catalog/starting-soon/slack.tmpl。食い違うと、catalog_test.go が失敗する。
// イベント名と場所は、あるときだけ出す。
const startingSoonText = `{{if .EventName}}【{{.EventName}}】
{{end}}まもなく開始します
{{.Name}}
開始時刻: {{.StartTime}}{{if .Location}}
場所: {{.Location}}{{end}}`

var startingSoon = newTemplate("starting-soon", startingSoonText)

// startingSoonData は、テンプレートに当てはめる値。Slack 用にエスケープ済みの文字列にする。
type startingSoonData struct {
	EventName string
	Name      string
	StartTime string // 15:30 の形式
	Location  string
}

func renderStartingSoon(n notice.Notice) (Message, error) {
	p := n.Program
	text, err := execute(startingSoon, startingSoonData{
		EventName: escaper.Replace(p.EventName()),
		Name:      escaper.Replace(p.Name()),
		StartTime: p.StartAt().Format("15:04"),
		Location:  escaper.Replace(p.Location()),
	})
	if err != nil {
		return Message{}, err
	}
	return Message{Text: text}, nil
}
