package template

import (
	"github.com/kotonara-tech/kototech-line-notification/backend/internal/domain/notice"
)

// startingSoonFlex は、プログラムがまもなく始まることを伝える、Flex Message のテンプレート。
// 正本は docs/catalog/starting-soon/line.tmpl。食い違うと、catalog_test.go が失敗する。
// 値は json 関数で差し込む(引用符や改行を含む値でも、JSON が壊れない)。場所とイベント名は、あるときだけ出す。
const startingSoonFlex = `{
  "type": "flex",
  "altText": {{json .AltText}},
  "contents": {
    "type": "bubble",
    "size": "mega",
    "hero": {"type": "image", "url": {{json .ImageURL}}, "size": "full", "aspectRatio": "40:21", "aspectMode": "cover"},
    "body": {
      "type": "box", "layout": "vertical", "paddingAll": "20px",
      "contents": [
        {"type": "text", "text": "まもなく開始", "size": "xs", "weight": "bold", "color": "#FFD98A"},
        {"type": "text", "text": {{json .Name}}, "size": "xl", "weight": "bold", "color": "#FFFFFF", "wrap": true, "maxLines": 3, "margin": "xs"},
        {
          "type": "box", "layout": "horizontal", "margin": "lg",
          "contents": [
            {"type": "text", "text": {{json .StartTime}}, "size": "xxl", "weight": "bold", "color": "#FFFFFF", "flex": 0},
            {
              "type": "box", "layout": "vertical", "margin": "xl", "justifyContent": "center",
              "contents": [
                {{- if .Location}}{"type": "text", "text": {{json .Location}}, "size": "sm", "weight": "bold", "color": "#FFFFFF", "wrap": true}{{if .EventName}},{{end}}{{end}}
                {{- if .EventName}}{"type": "text", "text": {{json .EventName}}, "size": "xs", "color": "#D9CCF0", "wrap": true}{{end}}
                {{- if not (or .Location .EventName)}}{"type": "text", "text": "に始まります", "size": "sm", "color": "#D9CCF0"}{{end}}
              ]
            }
          ]
        }
      ]
    },
    "footer": {
      "type": "box", "layout": "vertical", "paddingAll": "12px",
      "contents": [
        {"type": "button", "style": "primary", "color": "#6D4BC1", "height": "sm", "action": {"type": "uri", "label": "詳細を見る", "uri": {{json .DetailURL}}}}
      ]
    },
    "styles": {"body": {"backgroundColor": "#2A1A47"}, "footer": {"backgroundColor": "#2A1A47"}}
  }
}`

var startingSoon = newTemplate("starting-soon", startingSoonFlex)

// startingSoonData は、テンプレートに当てはめる値。ドメインの値を、表示用の文字列にしたもの。
type startingSoonData struct {
	AltText   string // 端末の通知とトーク一覧に出る文
	EventName string
	Name      string
	StartTime string // 15:30 の形式
	Location  string
	ImageURL  string
	DetailURL string
}

func renderStartingSoon(n notice.Notice) (Message, error) {
	p := n.Program
	start := p.StartAt().Format("15:04")
	alt := "まもなく開始 " + start + "〜 " + p.Name()
	if p.Location() != "" {
		alt += "(" + p.Location() + ")"
	}
	return renderJSON(startingSoon, startingSoonData{
		AltText:   truncate(alt, maxAltText),
		EventName: p.EventName(),
		Name:      p.Name(),
		StartTime: start,
		Location:  p.Location(),
		ImageURL:  n.HeroImageURL,
		DetailURL: n.DetailURL,
	})
}
