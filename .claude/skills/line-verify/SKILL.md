---
name: line-verify
description: LINE の Messaging API を直接呼んで、dev の公式アカウントから自分の userId だけにメッセージを push し、実際のトーク画面での見た目(Flex Message・altText・画像・ボタン)を確かめるスキル。Channel Secret は Secret Manager から取り、発行したトークンも含めて、シェルの変数・引数・出力に出さずに curl へ渡す。送る前に validate エンドポイントで形を確かめる。broadcast はしない。「LINE で見た目を確かめて」「LINE に試しに送って」「Flex Message を実機で見たい」「line-verify」と言われたとき、LINE の文面(docs/catalog の line.tmpl・examples.json)や docs/mocks のモックを変えたあとに画面で確かめたいときに使う。工程表と Job を通した配信確認(QA)は qa-release-professional を使う。
---

# line-verify

LINE の Messaging API を `curl` で直接呼び、dev の公式アカウントから**自分の userId だけに push** して、見た目を確かめる。工程表への入力や Job の実行は要らない。

- **broadcast はしない**。本番のコードは broadcast(友だち全員への一斉配信)だが、このスキルは確認のために、自分にだけ送る
- **送り先は dev だけ**。prod の Secret・チャンネルは使わない
- push も、月ごとの配信数(無料枠)を 1 通消費する

## 前提

| もの | 確かめ方 |
| --- | --- |
| `gcloud` にログイン済みで、dev の Secret `line-channel-secret` を読める | `gcloud auth list`。値は表示しない(下の「秘密の値の扱い」) |
| `gh` にログイン済み | `gh auth status` |
| `gcloud` に PATH が通っている | Claude Code の Bash は `~/.bashrc` を読まないので、`command not found` なら、インストール先の `bin`(`~/.bashrc` の `path.bash.inc` の行で分かる)を `PATH` に足して実行する |
| `curl`(7.55 以上。`-H @-` を使う)・`node` | `curl --version` |
| 送り先の userId(`U` + 32 桁の 16 進数) | LINE Developers コンソールの、dev のチャネルの「チャネル基本設定」→「あなたのユーザーID」。人に聞く。**リポジトリには書かない** |
| その userId のアカウントが、dev の公式アカウントを友だち追加している | 追加していないと届かない |

userId は秘密ではないが、個人に結びつく値なので、スキルやドキュメントに書き写さない。毎回、人に聞くか、人が設定した環境変数 `LINE_VERIFY_USER_ID` を使う。

## 秘密の値の扱い

Channel Secret と、発行したチャネルアクセストークンは、**シェルの変数・コマンドの引数・画面に出さない**。`gcloud` の出力を、パイプで次の順に渡す。

```
gcloud(Secret) → curl(トークンの発行。--data-urlencode client_secret@-)
  → node(レスポンスから、Authorization ヘッダーの行だけを作る) → curl -H @-(送信)
```

- `SECRET=$(gcloud …)` や `TOKEN=$(curl …)` のように変数に入れない。引数にも入れない(`ps` で見える)
- `gcloud secrets versions access` を単独で実行しない。トークンの発行のレスポンスを、そのまま表示しない
- `curl -v` / `--trace` を使わない(ヘッダーが出る)
- トークンは、アプリと同じ**ステートレスなチャネルアクセストークン**(`/oauth2/v3/token`。有効期間 約 15 分。発行数の上限がなく、取り消しも要らない)。validate と push で、それぞれ発行し直す
- Channel ID は秘密ではない(GitHub の Environment の Variable `LINE_CHANNEL_ID`)

## 手順

コマンドは、リポジトリの直下で実行する。

### 1. 送る内容を決める

既定は `docs/catalog/<種類>/examples.json` の `messages.line`。`make test` が Go のテンプレートとの一致を確かめているので、本番で送るものと同じ形になる。例は、`name` で選ぶ(一覧: `node -e 'for (const e of require("./docs/catalog/starting-soon/examples.json")) console.log(e.name)'`)。

- examples.json の `heroImageURL` は例のための値で、実在しないことがある(dev のバケットの `hero/0123abcd.jpg` は 404)。手順 2 で、メッセージの中のこの URL を `HERO_IMAGE_URL` に差し替えて送る。既定は、アプリの既定の画像(`docs/engineering/05-message-design.md` の「既定の画像」)。別の画像で確かめるときは、実在する公開 URL を `HERO_IMAGE_URL` に入れる。リンク(`detailURL`)は差し替えない
- LINE は、画像を表示するときに取りに行く。validate は、画像の URL が実在するかを見ないので、404 でも通り、トークでは画像が空白になる
- 試作の Flex Message など、任意のメッセージ(`messages` の 1 要素の JSON)を送ってもよい

### 2. 本文のファイルを作る

```bash
PROJECT=$(gh variable get GCP_PROJECT_ID --env dev)
CHANNEL_ID=$(gh variable get LINE_CHANNEL_ID --env dev)
USER_ID=${LINE_VERIFY_USER_ID:?送り先の userId を設定する}
HERO_IMAGE_URL=${HERO_IMAGE_URL:-https://kotonara.tech/wp-content/uploads/2026/10/connpass-408629.png}
PAYLOAD=$(mktemp --suffix=.json)
node -e '
const [file, name, to, hero, out] = process.argv.slice(1);
if (!/^U[0-9a-f]{32}$/.test(to)) { console.error("userId の形式が不正"); process.exit(1); }
const ex = require(require("path").resolve(file)).find((e) => e.name === name);
if (!ex) { console.error("例が見つからない: " + name); process.exit(1); }
const msg = JSON.parse(JSON.stringify(ex.messages.line).split(ex.heroImageURL).join(hero));
require("fs").writeFileSync(out, JSON.stringify({ to, messages: [msg] }));
' docs/catalog/starting-soon/examples.json "すべての項目あり" "$USER_ID" "$HERO_IMAGE_URL" "$PAYLOAD"
```

任意のメッセージを送るときは、`{ "to": "<userId>", "messages": [<メッセージ>] }` を `$PAYLOAD` に書く(1 回に 5 件まで)。

### 3. トークンを発行して送る関数を用意する

同じシェルで定義する。引数は、送り先のエンドポイントのパスだけ(秘密の値は引数に取らない)。

```bash
line_call() {
  ( set -o pipefail
    gcloud secrets versions access latest --secret=line-channel-secret --project="$PROJECT" \
      | tr -d '\r\n' \
      | curl -sS -X POST https://api.line.me/oauth2/v3/token \
          --data-urlencode grant_type=client_credentials \
          --data-urlencode "client_id=$CHANNEL_ID" \
          --data-urlencode client_secret@- \
      | node -e '
          const r = JSON.parse(require("fs").readFileSync(0, "utf8"));
          if (!r.access_token) { console.error("トークンの発行に失敗: " + JSON.stringify({ error: r.error, error_description: r.error_description })); process.exit(1); }
          process.stdout.write("Authorization: Bearer " + r.access_token + "\n");' \
      | curl -sS -H @- -H 'Content-Type: application/json' \
          --data @"$PAYLOAD" -w '\nHTTP %{http_code}\n' "https://api.line.me$1" )
}
```

トークンの発行に失敗したときは、`node` が `error` だけを表示して止まる(最後の `curl` は、認証なしで送られ 401 になる。届くことはない)。

### 4. validate で形を確かめる(送られない)

```bash
line_call /v2/bot/message/validate/push
```

`{}` と `HTTP 200` なら、形は正しい。400 なら、`details` に壊れている場所が出るので、直してから進む。validate は、画像の URL が実在するかまでは見ない。

### 5. 送り先と内容を示して、了承を待つ

送り先の userId、送る例の名前、validate の結果を示し、**送ってよいかを人に聞く**。

### 6. push する

```bash
line_call /v2/bot/message/push
rm -f "$PAYLOAD"
```

`HTTP 200` と `sentMessages` が返れば、送れている。

### 7. 見た目を確かめてもらう

届いたら、実際のトーク画面で見てもらい、結果を聞く。**届いたこと・見た目が正しいことは、API の 200 からは分からない**ので、自分で合格にしない。

確認の観点の例: スマホの通知とトーク一覧に出る文(`altText`)、Flex Message のレイアウト・色・文字の折り返し、画像、ボタンのリンク先。PC 版 LINE でも見え方を確かめると、`docs/mocks/` のモックとの違いが分かりやすい。

## 失敗したとき

| 症状 | 対処 |
| --- | --- |
| トークンの発行が `invalid_client` | Secret の値(最新の version)が、`LINE_CHANNEL_ID` のチャネルの Channel Secret か確かめる。値は表示せず、人に確かめてもらう |
| validate・push が 400 | `details` の `property` が、壊れている場所。Flex Message Simulator で確かめると早い |
| push が 200 なのに届かない | userId が dev のチャネル(同じプロバイダー)のものか、友だち追加しているか、ブロックしていないか |
| 429 | 月の配信数の上限か、レート制限。日を改めるか、配信数を確かめる |
| `gcloud` が `PERMISSION_DENIED` | ログイン中のアカウントに、dev の Secret を読む権限があるか(`gcloud auth list`) |
