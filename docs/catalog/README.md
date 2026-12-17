# catalog

配信するメッセージの正本。通知の種類ごと・配信先ごとに、文面のテンプレートと、実際に送る内容の例を置く。

Go のコード(`backend/internal/infrastructure/{line,slack}/template`)は、ここのテンプレートと同じ文字列で、メッセージを組み立てる。食い違うと、`make test` が失敗する。

## 構成

| パス | 内容 |
| --- | --- |
| `<通知の種類>/line.tmpl` | LINE の文面(Go の `text/template` の書き方) |
| `<通知の種類>/slack.tmpl` | Slack の文面(同上) |
| `<通知の種類>/examples.json` | 工程表の値と、そのとき配信先ごとに送るメッセージ(API に渡す形。送信先は除く) |

## 通知の一覧

| 種類 | 届く条件 | 配信先 |
| --- | --- | --- |
| [starting-soon](starting-soon/examples.json) | プログラムの開始まで `NOTIFY_LEAD_MINUTES`(既定 10 分)以内で、開始前。詳細は [04-timetable-sheet.md](../engineering/04-timetable-sheet.md) の「通知の動き」 | LINE([文面](starting-soon/line.tmpl))、Slack([文面](starting-soon/slack.tmpl)) |

## テンプレートで使える値(`starting-soon`)

| 値 | 内容 | 空になるか |
| --- | --- | --- |
| `{{.EventName}}` | イベント名 | なる(`{{if}}` で囲む) |
| `{{.Name}}` | プログラム名 | ならない |
| `{{.StartTime}}` | 開始時刻(`15:30` の形式) | ならない |
| `{{.Location}}` | 場所 | なる(`{{if}}` で囲む) |

- Slack では、値に含まれる `&` `<` `>` を `&amp;` `&lt;` `&gt;` に置き換えて送る(画面には元の文字で出る)。工程表の値が、全員へのメンション(`<!channel>`)などとして解釈されないようにするため
- Slack の装飾(`*太字*` など)は使わない(`mrkdwn: false`)。工程表の値に `*` や `_` があっても、そのまま表示する

## 変更する手順

文面を変えるとき:

1. `line.tmpl` / `slack.tmpl` を直す
2. `examples.json` の、送るメッセージを直す
3. Go のテンプレート(`backend/internal/infrastructure/<配信先>/template/starting_soon.go`)を、同じ内容に直す
4. `make test` で、一致を確かめる(`go test` を直接使うときは、`-count=1` を付ける。付けないと、前回の結果が使われ、食い違いを見逃すことがある)

通知の種類を足すときは、種類の名前(`notice.Kind` の文字列)のディレクトリを作り、3 つのファイルを置く。Go 側の手順は [03-backend.md](../engineering/03-backend.md) の「通知の文面(テンプレート)」。
