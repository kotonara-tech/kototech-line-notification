---
name: slack-verify
description: Slack の Web API(chat.postMessage)を直接呼んで、dev のチャンネルにメッセージを送り、実際の画面での見た目(Block Kit・mrkdwn・改行・エスケープ)を確かめるスキル。Bot Token は Secret Manager から取り、シェルの変数・引数・出力に出さずに curl へ渡す。「Slack で見た目を確かめて」「Slack に試しに送って」「slack-verify」と言われたとき、Slack の文面(docs/catalog の slack.tmpl・examples.json)を変えたあとに画面で確かめたいときに使う。工程表と Job を通した配信確認(QA)は qa-release-professional を使う。
---

# slack-verify

Slack の `chat.postMessage` を `curl` で直接呼び、dev のチャンネルに 1 件送って、見た目を確かめる。工程表への入力や Job の実行は要らない。

**送り先は dev だけ**。prod の Secret・チャンネルには送らない。

## 前提

| もの | 確かめ方 |
| --- | --- |
| `gcloud` にログイン済みで、dev の Secret `slack-bot-token` を読める | `gcloud auth list`。値は表示しない(下の「秘密の値の扱い」) |
| `gh` にログイン済み | `gh auth status` |
| `gcloud` に PATH が通っている | Claude Code の Bash は `~/.bashrc` を読まないので、`command not found` なら、インストール先の `bin`(`~/.bashrc` の `path.bash.inc` の行で分かる)を `PATH` に足して実行する |
| `curl`(7.55 以上。`-H @-` を使う)・`node` | `curl --version` |
| Bot が dev のチャンネルに招待されている | 送って `not_in_channel` が返ったら招待する |

## 秘密の値の扱い

Bot Token は、**シェルの変数・コマンドの引数・画面に出さない**。`gcloud` の出力を、パイプで `curl -H @-`(ヘッダーを標準入力から読む)に直接渡す。

- `TOKEN=$(gcloud …)` のように変数に入れない。`-H "Authorization: Bearer $(gcloud …)"` も使わない(引数は `ps` で見える)
- `gcloud secrets versions access` を単独で実行しない(値が画面に出る)
- `curl -v` / `--trace` を使わない(ヘッダーが出る)
- チャンネル ID は秘密ではない(GitHub の Environment の Variable)

## 手順

コマンドは、リポジトリの直下で実行する。

### 1. 送る内容を決める

既定は `docs/catalog/<種類>/examples.json` の `messages.slack`。`make test` が Go のテンプレートとの一致を確かめているので、本番で送るものと同じ形になる。例は、`name` で選ぶ(一覧: `node -e 'for (const e of require("./docs/catalog/starting-soon/examples.json")) console.log(e.name)'`)。

- examples.json の `heroImageURL` は例のための値で、実在しないことがある(dev のバケットの `hero/0123abcd.jpg` は 404)。手順 2 で、メッセージの中のこの URL を `HERO_IMAGE_URL` に差し替えて送る。既定は、アプリの既定の画像(`docs/engineering/05-message-design.md` の「既定の画像」)。別の画像で確かめるときは、実在する公開 URL を `HERO_IMAGE_URL` に入れる。リンク(`detailURL`)は差し替えない
- Slack は、送るときに画像ブロック(`image_url`)の画像を取りに行く。取れないと、`invalid_blocks`(`downloading image failed`)で送れない

試作の Block Kit など、任意の JSON(`chat.postMessage` の本文から `channel` を除いたもの)を送ってもよい。

### 2. 本文のファイルを作る

```bash
PROJECT=$(gh variable get GCP_PROJECT_ID --env dev)
CHANNEL=$(gh variable get SLACK_CHANNEL_ID --env dev)
HERO_IMAGE_URL=${HERO_IMAGE_URL:-https://kotonara.tech/wp-content/uploads/2026/10/connpass-408629.png}
PAYLOAD=$(mktemp --suffix=.json)
node -e '
const [file, name, channel, hero, out] = process.argv.slice(1);
const ex = require(require("path").resolve(file)).find((e) => e.name === name);
if (!ex) { console.error("例が見つからない: " + name); process.exit(1); }
const msg = JSON.parse(JSON.stringify(ex.messages.slack).split(ex.heroImageURL).join(hero));
require("fs").writeFileSync(out, JSON.stringify({ channel, ...msg }));
' docs/catalog/starting-soon/examples.json "すべての項目あり" "$CHANNEL" "$HERO_IMAGE_URL" "$PAYLOAD"
```

任意の JSON を送るときは、`node -e` の代わりに、そのファイルに `channel` を足して `$PAYLOAD` に書く。

### 3. 送り先と内容を示して、了承を待つ

チャンネル ID、送る例の名前、本文(`$PAYLOAD` の中身)を示し、**送ってよいかを人に聞く**。チャンネルのメンバー全員に見える。

### 4. 送る

```bash
set -o pipefail
gcloud secrets versions access latest --secret=slack-bot-token --project="$PROJECT" \
  | tr -d '\r\n' | sed 's/^/Authorization: Bearer /' \
  | curl -sS -H @- -H 'Content-Type: application/json; charset=utf-8' \
      --data @"$PAYLOAD" https://slack.com/api/chat.postMessage \
  | node -e 'const r = JSON.parse(require("fs").readFileSync(0, "utf8")); console.log(JSON.stringify({ ok: r.ok, error: r.error, ts: r.ts, warning: r.warning, response_metadata: r.response_metadata }));'
rm -f "$PAYLOAD"
```

- `"ok": true` なら、送れている。Slack の API は、失敗でも HTTP 200 を返すので、`ok` と `error` を見る
- レスポンスに Token は含まれないが、必要な項目だけを表示する
- `ok: true` で `warning: ignored_extra_attributes_for_image_block` が付くことがある。画像ブロックの属性は `type`・`image_url`・`alt_text` だけ(すべて必須)で、余計な属性はない。送れて、画像も出ているなら、無視してよい(2026-12 に確かめた)

### 5. 見た目を確かめてもらう

送れたら、チャンネルで実際に見てもらい、結果を聞く。**届いたこと・見た目が正しいことは、API の `ok` からは分からない**ので、自分で合格にしない。

確認の観点の例: 画像、見出し(`header`)、開始・場所の 2 列(`fields`)、補足の行(`context`)、「詳細を見る」のリンク、改行の位置、`&` `<` `>` などの記号がそのまま出るか、全員へのメンションとして解釈されていないか、通知(プッシュ)に出る文。

## 失敗したとき

| `error` | 対処 |
| --- | --- |
| `not_in_channel` | Bot を dev のチャンネルに招待する |
| `channel_not_found` | `SLACK_CHANNEL_ID`(チャンネル名ではなく `C…` の ID)を確かめる |
| `invalid_auth` / `not_authed` | Secret の値(最新の version)が、dev のワークスペースの Bot Token か確かめる。値は表示せず、人に確かめてもらう |
| `invalid_blocks` | `response_metadata.messages` に、壊れている場所が出る。`downloading image failed` は、画像の URL が取れない(`HERO_IMAGE_URL` を、実在する公開 URL にする) |
| `gcloud` が `PERMISSION_DENIED` | ログイン中のアカウントに、dev の Secret を読む権限があるか(`gcloud auth list`) |
