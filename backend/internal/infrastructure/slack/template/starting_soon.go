package template

import (
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
)

// startingSoonBlocks は、プログラムがまもなく始まることを伝える、Block Kit のテンプレート。
// 正本は docs/catalog/starting-soon/slack.tmpl。食い違うと、catalog_test.go が失敗する。
const startingSoonBlocks = `{
  "text": {{json .AltText}},
  "blocks": [
    {"type": "image", "image_url": {{json .ImageURL}}, "alt_text": "イベントの画像"},
    {"type": "header", "text": {"type": "plain_text", "text": {{json .Name}}}},
    {
      "type": "section",
      "fields": [
        {"type": "mrkdwn", "text": {{json (printf "*開始*\n%s" .StartTime)}}}
        {{- if .Location}}, {"type": "mrkdwn", "text": {{json (printf "*場所*\n%s" .Location)}}}{{end}}
      ]
    },
    {"type": "context", "elements": [{"type": "mrkdwn", "text": {{json (printf "まもなく開始します%s" .EventSuffix)}}}]},
    {"type": "section", "text": {"type": "mrkdwn", "text": {{json (printf "<%s|詳細を見る>" .DetailURL)}}}}
  ],
  "unfurl_links": false,
  "unfurl_media": false
}`

var startingSoon = newTemplate("starting-soon", startingSoonBlocks)

// startingSoonData は、テンプレートに当てはめる値。mrkdwn と text に入る値は、エスケープ済みにする。
// 見出し(Name)は plain_text のため、エスケープせず、150 文字に切り詰める。
type startingSoonData struct {
	AltText     string
	Name        string
	StartTime   string // 15:30 の形式
	Location    string
	EventSuffix string // イベント名があれば「  |  イベント名」、なければ空
	ImageURL    string
	DetailURL   string // 設定で検査済み(https で、| < > を含まない)
}

func renderStartingSoon(n notice.Notice) (Message, error) {
	p := n.Program
	start := p.StartAt().Format("15:04")
	alt := "まもなく開始 " + start + "〜 " + p.Name()
	if p.Location() != "" {
		alt += "(" + p.Location() + ")"
	}
	suffix := ""
	if p.EventName() != "" {
		suffix = "  |  " + escaper.Replace(p.EventName())
	}
	return renderJSON(startingSoon, startingSoonData{
		AltText:     escaper.Replace(alt),
		Name:        truncate(p.Name(), maxHeader),
		StartTime:   start,
		Location:    escaper.Replace(p.Location()),
		EventSuffix: suffix,
		ImageURL:    n.HeroImageURL,
		DetailURL:   n.DetailURL,
	})
}
