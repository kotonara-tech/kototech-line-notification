# 03. バックエンド

`backend/` に置く Go のアプリケーション。基本は **DDD(ドメイン駆動設計)の構成**で開発する。

MVP は「起動して処理し、終了する」Cloud Run Job として動かす。将来、同じコードベースに API(HTTP)を追加する可能性があるため、**エントリポイントで環境変数 `ROLE` によりプロセスの役割を切り替える**(Job でも `ROLE` を使う)。

インフラ側の構成は [02-infra.md](02-infra.md) を参照。

## 方針

- ビルドする Go バイナリ(コンテナイメージ)は **1 つだけ**(D13)
- 起動時の環境変数 `ROLE` でやることを切り替える。役割ごとにバイナリやイメージを分けない
- ビジネスルール(いつ・何を通知するか)は **ドメイン層に閉じ込め**、Sheets / LINE などの外部サービスの事情をドメインに持ち込まない
- 工程表の列の形式は [04-timetable-sheet.md](04-timetable-sheet.md) を正本とし、読み取りは infrastructure 層に閉じ込める(形式が変わってもドメインとユースケースは変えない)

## 責務(MVP)

1. 工程表(スプレッドシート)を Sheets API で読む
2. 現在時刻から n 分以内に始まる、未通知のプログラムを判定する
3. 設定されたすべての配信先(LINE、Slack)へ通知を送る
4. 配信先ごとに、通知済みを工程表に記録する

通知ロジックはすべてここに置く。GAS は使わない。

## 起動方式

### 環境変数

| 環境変数 | 内容 | 必須 | 由来 |
| --- | --- | --- | --- |
| `ROLE` | **このプロセスの役割**。`scan`(MVP)/ `api`(将来) | 常に必須 | Terraform(平文) |
| `APP_ENV` | `dev` / `prod`(ローカル実行は `local`) | 常に必須 | Terraform(平文) |
| `SPREADSHEET_ID` | 工程表のスプレッドシート ID | `ROLE=scan` のとき必須 | Terraform(平文) |
| `SHEET_NAME` | 工程表のシート名 | 任意(既定 `工程表`) | - |
| `NOTIFY_LEAD_MINUTES` | 開始の何分前から通知するか(1〜1440) | 任意(既定 10) | Terraform(平文) |
| `LINE_CHANNEL_ID` | LINE チャネル ID(ステートレスなアクセストークンの発行に使う。秘匿情報ではない) | LINE へ送信する ROLE で必須 | Terraform(平文) |
| `LINE_CHANNEL_SECRET` | LINE チャネルシークレット(アクセストークンの発行と、Webhook の署名検証に使う) | LINE へ送信する ROLE で必須 | Secret Manager |
| `SLACK_CHANNEL_ID` | 通知を投稿する Slack のチャンネル ID | 任意。`SLACK_BOT_TOKEN` とセットで、両方空なら LINE だけに配信する。片方だけならエラー | Terraform(平文) |
| `SLACK_BOT_TOKEN` | Slack の Bot User OAuth Token(`xoxb-`) | 同上 | Secret Manager |
| `HERO_IMAGE_BUCKET` | 取り込んだヒーロー画像を置く、公開のバケット | 任意。未設定なら取り込まず、常に既定の画像を送る | Terraform(平文) |
| `FALLBACK_HERO_IMAGE_URL` | ヒーロー画像がないときの、既定の画像の URL | 任意(既定は、アプリの既定値) | Terraform(平文。設定したときだけ) |
| `DETAIL_URL` | 通知の「詳細を見る」のリンク先 | 任意(既定は、アプリの既定値) | Terraform(平文。設定したときだけ) |
| `PORT` | 待ち受けポート | `ROLE=api` のとき | Cloud Run が設定 |

- 切り替えの環境変数は **`ROLE` に一本化**する。Job でも `ROLE` を使い、処理ごとに別の切り替え用の環境変数は持たない

### 秘匿情報の扱い

- `LINE_CHANNEL_SECRET` などの秘匿情報は **Secret Manager に保管し、Cloud Run が環境変数として注入**する(Terraform の `secret_env_vars`)
- アプリは Secret Manager の API を呼ばない。環境変数を読むだけにする(SDK 依存と権限が増えない)
- 注入するのは、その Job / サービスが実際に使う Secret だけにする(最小権限)
- **チャネルアクセストークンは保管しない**。アプリが実行のたびに発行する(次節)
- 秘匿情報はログに出さない。config では専用の型(`String()` / JSON 出力をマスクする)で保持する
- 必須の環境変数が欠けていれば、起動時に終了コード 2 で止める(トークンの発行を試みない)

### LINE の認証(アクセストークンの自動発行)

LINE のアクセストークンは、**ステートレスなチャネルアクセストークン**(有効期間 約 15 分)を使う。人が発行・更新・ローテーションするトークンを持たない(手作業のミスを避ける)。

- 発行: `POST https://api.line.me/oauth2/v3/token`(`grant_type=client_credentials`、`client_id` = チャネル ID、`client_secret` = チャネルシークレット)。レスポンスの `access_token` と `expires_in` を使う(仕様は公式で確認する)
- **ミドルウェアとして実装する**: `infrastructure/line` の中で、`http.RoundTripper` を包む認証用トランスポートが、リクエストのたびに有効なトークンを `Authorization: Bearer` に付ける。呼び出し側(`Notifier`、ユースケース、ドメイン)は、トークンの存在を意識しない
  - トークンはプロセスのメモリにだけ保持する。有効期限の少し前(余裕を持たせる)になったら、自動で再発行する
  - 並行して呼ばれても、発行は 1 回にまとめる(排他する)
  - `401` が返ったら、トークンを破棄して **1 回だけ**再発行して再試行する(それでも失敗すれば、エラーとして返す)
- Job は短時間で終了するので、通常は実行ごとに 1 回の発行で済む
- 発行に失敗した場合は、送信せずに終了コード 1 で終わる(次の分の実行で再試行される)
- 発行したトークンは、ログに出さない

**自動化できないもの**: チャネルシークレット(長期の認証情報)は、LINE 側に再発行の API がなく、コンソールでの手作業になる。漏洩時などに限られ、頻度は低い。手順は `02-infra.md` に残し、再発行したらすぐに Secret Manager に新しい version を追加する(`latest` を読むため、アプリの再デプロイは不要)。

### ROLE による切り替え

```mermaid
flowchart TD
    Start[main] --> Cfg[config を読み込む<br/>ROLE を検証]
    Cfg -->|ROLE=scan| Scan[scan ランナー<br/>1 回実行して終了]
    Cfg -->|ROLE=api<br/>将来| Api[api ランナー<br/>HTTP サーバ]
    Cfg -->|未設定・未知の ROLE| Err[エラー出力して終了コード 2]
    Scan --> UC[scan ユースケース]
    Api -.-> Web[HTTP ハンドラ<br/>Webhook など]
    UC --> Exit[処理結果を終了コードに変換]
```

| ROLE | 動作 | 実行基盤 | 状態 |
| --- | --- | --- | --- |
| `scan` | 工程表を読み、開始間近のプログラムを通知して終了する(1 回実行) | Cloud Run Job(Scheduler が起動) | MVP |
| `api` | HTTP サーバとして `PORT` で待ち受ける | Cloud Run Service(将来、Terraform にモジュールを追加) | 未実装。`ROLE=api` で起動した場合は「未実装」のエラーで終了コード 2 |

- `ROLE` は**必須**。未設定でも既定値で動かさず、エラーにする(設定ミスで想定外の動作をすることを防ぐ)
- 各 ROLE は、共通の `Runner`(`Run(ctx) error`)として実装し、`main` は `ROLE` に対応する Runner を呼ぶだけにする。切り替えの在りか:
  - `internal/config/config.go`: `ROLE` を読み、`scan` / `api` 以外と未設定をエラー(終了コード 2)にする
  - `internal/bootstrap/bootstrap.go` の `NewRunner`: `switch cfg.Role` で、ROLE に対応する Runner を選ぶ(`scan` のみ実装。`api` は「未実装」のエラー)
  - `cmd/notifier/main.go`: 設定を読み、`NewRunner` の結果を実行して、終了コードにする(役割ごとの処理は持たない)
- 役割を増やすときは、`ROLE` の値・Runner・(必要なら)ユースケースを追加する。Job なら同じイメージを使う Job を Terraform に足し、API なら Cloud Run Service のモジュールを足す
- 必須の環境変数は `ROLE` ごとに検証する。足りなければ、起動時に**一括で**エラーを出して終了する
- `ROLE=scan` ではポート待ち受け・ヘルスチェック・Webhook 受信は持たない

### 終了コード

| コード | 意味 |
| --- | --- |
| 0 | 正常終了 |
| 1 | 処理の失敗(送信失敗、外部 API エラーなど) |
| 2 | 設定エラー(`ROLE` が未設定・未知、必須の環境変数の欠落) |

Cloud Run Job は終了コードで成否を判定する。

## レイヤー構成(DDD)

```mermaid
flowchart BT
    Infra[infrastructure<br/>sheets / line / slack / clock] --> App
    Iface[interfaces<br/>job / api] --> App
    App[application<br/>ユースケース・ポート] --> Domain[domain<br/>program / notice]
    Boot[bootstrap<br/>依存の組み立て] --> Infra
    Boot --> Iface
    Main[cmd/notifier<br/>エントリポイント] --> Boot
    Main --> Config[config]
```

| 層 | 責務 | 依存してよいもの |
| --- | --- | --- |
| `domain` | ビジネスルール。エンティティ・値オブジェクト・ドメインサービス・リポジトリのインターフェース | 標準ライブラリのみ(外部ライブラリ・他の層に依存しない) |
| `application` | ユースケースの手順。外部サービスのポート(インターフェース)を定義して呼び出す | `domain` |
| `infrastructure` | ポート・リポジトリの実装(Sheets、LINE、Slack、時計)。外部 API の事情はここで吸収する | `domain` / `application` |
| `interfaces` | 入口のアダプタ。`job`(ROLE ごとのバッチ Runner)、将来の `api`(HTTP ハンドラ) | `application` |
| `bootstrap` | 依存の組み立て(Composition Root)。具体実装を選んでユースケースに注入する | すべて |
| `config` | 環境変数の読み込みと検証 | 標準ライブラリのみ |

- **依存は内側(domain)に向かう一方向**。`domain` は他の層を import しない
- 依存方向の違反は、`golangci-lint` の `depguard` で検出する(`backend/.golangci.yml` に設定済み)。`domain` は標準ライブラリと自分自身だけ、`application` は標準ライブラリと `domain` と自分自身だけを許可する許可リスト方式で、外部ライブラリや外側の層は、列挙しなくてもすべて拒否される
- 境界づけられたコンテキストは MVP では 1 つ(通知)。CQRS・イベントソーシングなどは導入しない(必要になるまで足さない)

### ユビキタス言語

| 日本語 | コード | 説明 |
| --- | --- | --- |
| 工程表 / タイムテーブル | (`ProgramRepository` の実体) | スプレッドシート。ドメインには「工程表」という概念を出さず、プログラムの集まりとして扱う |
| プログラム | `Program` | イベント内の 1 つの進行単位。**集約ルート** |
| 開始時刻 | `StartAt` | プログラムの開始日時(`time.Time`、JST で解釈) |
| 配信先 | `Destination`(`line` / `slack`) | 通知を送る先の種類。宛先の詳細(チャンネル ID など)は持たない |
| 通知済み | `NotifiedAt` | 通知した日時。**配信先ごと**に持ち、なければ未通知 |
| リードタイム(n 分) | `LeadTime` | 開始の何分前から通知するか |
| 通知の種類 | `notice.Kind`(例: `KindStartingSoon`) | 何を通知するか。文面は持たない |
| 開始間近通知 | `notice.NewStartingSoon` | 「まもなく開始します」を伝える通知。文面は `infrastructure/line/template/starting_soon.go` のテンプレートで作る |

### ドメイン層

```go
// domain/program

type ID string

type Program struct {
    id            ID
    eventName     string
    name          string
    location      string
    startAt       time.Time
    notifyEnabled bool
    destinations  []Destination // このプログラムを通知する配信先(工程表の行ごとに決まる)
    notifiedAt    map[Destination]time.Time // 配信先ごと
}

// 配信先 d への通知対象か。d がこのプログラムの配信先に含まれ、開始まで leadTime 以内で、開始前で、未通知。
func (p *Program) IsDueForNotice(d Destination, now time.Time, lead LeadTime) bool

// 通知済みにする。すでに通知済みならエラー(冪等性をドメインで守る)
func (p *Program) MarkNotified(d Destination, at time.Time) error

// リポジトリ(インターフェースのみ。実装は infrastructure)
type Repository interface {
    ListAll(ctx context.Context) ([]*Program, error)
    Save(ctx context.Context, p *Program, d Destination) error // 通知済みの記録
}
```

- 「開始まで n 分以内かつ未通知」「開始済みは対象外」(D6)は `IsDueForNotice` に置く。**時刻は引数で受け取り、`time.Now()` を直接呼ばない**
- `domain/notice` は、「何を通知するか」(種類 `Kind`、元になるプログラム、重複判定のキー)だけを持つ値オブジェクト。**文面は持たない**(下記「通知の文面(テンプレート)」)
- フィールドは、工程表の列([04-timetable-sheet.md](04-timetable-sheet.md))に対応する: イベント名・プログラム名・場所・開始日時・通知するか・通知済みの日時

### アプリケーション層

```go
// application/port
type Notifier interface {
    Notify(ctx context.Context, n notice.Notice) error
}
type Clock interface {
    Now() time.Time
}

// application/scan
type Target struct { // 1 つの配信先と、送る手段
    Destination program.Destination
    Notifier    port.Notifier
}
type UseCase struct {
    Programs program.Repository
    Targets  []Target // 1 つの通知を、すべてへ送る(1:n)
    Clock    port.Clock
    Lead     program.LeadTime
    Logger   *slog.Logger
}

func (u *UseCase) Execute(ctx context.Context) error
```

`scan.UseCase.Execute` の手順:

```mermaid
flowchart TD
    A[Clock.Now] --> B[Repository.ListAll]
    B --> C[各 Program × 配信先 について<br/>IsDueForNotice]
    C -->|対象なし| Z[正常終了]
    C -->|対象あり| D[Notifier.Notify]
    D -->|成功| E[Program.MarkNotified → Repository.Save]
    D -->|失敗| F[ログ出力・失敗を記録]
    E --> G{次の Program × 配信先}
    F --> G
    G -->|残りあり| C
    G -->|なし| H{失敗が 1 件以上?}
    H -->|はい| Err[エラーを返す → 終了コード 1]
    H -->|いいえ| Z
```

- **1 件の失敗で全体を止めない**。ほかの配信先・ほかのプログラムへの通知は続行し、最後に失敗があればエラーを返す(終了コード 1)
- **冪等にする**: 通知済みの記録を信頼の源とし、同じプログラムを、同じ配信先へ二重送信しない。片方の配信先だけ失敗したときは、次回の実行で、失敗した方だけに送り直す。Job の実行が重なる場合の排他は Q11 で決める
- **読み取りは 1 回にまとめる**: `ListAll` で工程表全体を 1 回で読む(Sheets API の割り当て節約)
- 送信と記録の順序は「送信 → 記録」。記録に失敗しても、次回の実行で同じ Retry Key(プログラム ID から決まる UUID)で送るため、LINE 側で重複として扱われ(409)、二重配信にはならない。409 は成功として扱い、通知済みを記録し直す
- **Slack には、同じ重複の判定がない**。送信したあとに記録へ失敗した、応答を受け取れなかった、実行が重なった、のいずれかのときは、二重に投稿されうる(D42)。通知漏れより、まれな二重投稿を許容する
- 1 回の実行は短時間で終わらせる(Job のタイムアウトは 300 秒、再試行なし)

### インフラストラクチャ層

| パッケージ | 実装するもの | 使うもの | 認証 |
| --- | --- | --- | --- |
| `infrastructure/sheets` | `program.Repository` | `google.golang.org/api/sheets/v4` | Application Default Credentials(実行用サービスアカウント) |
| `infrastructure/line` | `port.Notifier`(LINE の **broadcast** で全友だちへ送る)と、トークン自動発行の認証トランスポート | 標準 `net/http`(`POST /v2/bot/message/broadcast`、`POST /oauth2/v3/token`。公式 SDK は使わない: D30) | `LINE_CHANNEL_ID` + `LINE_CHANNEL_SECRET`(ステートレスなトークンを発行) |
| `infrastructure/slack` | `port.Notifier`(1 つのチャンネルへ投稿する)。Slack は失敗でも HTTP 200 を返すため、本文の `ok` で判定する | 標準 `net/http`(`POST /api/chat.postMessage`) | `SLACK_BOT_TOKEN`(期限なし。Token Rotation は使わない) |
| `infrastructure/heroimage` | `port.HeroImages`(工程表の画像の URL を取得・検査・描き直して、公開バケットに取り込む。[05-message-design.md](05-message-design.md)) | `google.golang.org/api/storage/v1`、`golang.org/x/image/draw` | Application Default Credentials(実行用サービスアカウント) |
| `infrastructure/clock` | `port.Clock` | 標準ライブラリ | - |

- **LINE への送信は broadcast のみ**。送信先(ユーザー ID・グループ ID)をドメインに持たない(ドメインが持つのは、通知済みを分けるための `Destination` の名前だけ)。`Notifier` は「通知内容」だけを受け取る
- **二重送信の防止にリトライキーを使う**: LINE の broadcast には、同じ `X-Line-Retry-Key`(UUID)のリクエストを重複して配信しない仕組みがある。`notice.Notice` に、プログラム ID と通知の種類から決まる安定したキー(UUID v5 など)を持たせ、送信時に付与する。通知済みの記録(工程表)に加えた、二重の防止策になる(有効期間などの仕様は公式を確認する。Q11)
- **工程表のカラム構成との対応(行 ⇔ `Program`)は `infrastructure/sheets` に閉じ込める**(防腐層)。シートのレイアウトが変わっても、ドメインは変わらない
- 時刻は JST(`Asia/Tokyo`)で解釈する。コンテナにタイムゾーンデータがなくても動くよう、`time/tzdata` を import して埋め込む
- ローカル開発では、`gcloud auth application-default login` またはサービスアカウントの偽装を使う(鍵ファイルは作らない)

### 通知の文面(テンプレート)

文面の正本は [docs/catalog](../catalog/README.md)。コードは、同じ内容の**配信先ごと・種類ごとのテンプレート**で組み立てる。catalog はコンテナのビルドの範囲(`backend/`)の外にあり、バイナリに埋め込めないため、コードに写しを持ち、一致をテスト(`internal/catalogtest`)で守る。テンプレートは、Go のファイルの中に直接書く(`text/template`)。

```
domain/notice            通知の種類(Kind)・元のプログラム・キー。文面を持たない
        ↑ 依存
infrastructure/line/template   種類ごとのテンプレートと、値の当てはめ(starting_soon.go など)
        ↑ 呼ぶ
infrastructure/line      Notifier が、通知を受け取り、template.Render で LINE のメッセージにして送る

infrastructure/slack と slack/template も、同じ形
```

- **設計上の判断(通常と違う点)**: 通常は、文面をドメインに置く。ここでは意図的に、**LINE に送る側(infrastructure/line)に置く**。このソフトは、複数のテンプレートメッセージ(text、将来は Flex など、送る形式が違うもの)を使う。文面と LINE の形式は、セットで変わるため、ドメインに置くと、形式の事情がドメインに入り込む。依存の向きは、`infrastructure → domain` のまま(ドメインは、テンプレートを知らない)
- `template.Render(notice)` が、通知の種類に対応するテンプレートで、LINE のメッセージ(`template.Message`)を返す。`Message` は、`text`(本文)と `flex`(代替テキストと contents)の両方を表せる
- テンプレートに当てはめる値は、種類ごとの**表示用の構造体**(例: `startingSoonData`)に、ドメインの値を詰めて渡す。時刻の書式(`15:04`)などは、ここで決める
- 書き方の誤り(未定義の値の参照など)は、`missingkey=error` で、黙って空にせず、エラーにする
- Flex Message のテンプレートでは、関数 `json` で、値を JSON の文字列として差し込む(引用符や改行があっても、JSON が壊れない)
- 通知の種類を足す手順:
  1. `domain/notice` に、`Kind` と `NewXxx` を足し、`AllKinds` にも足す(キーは `<Kind>:<プログラム ID>` から作る。**既存の `Kind` の文字列は変えない**。変えると、同じ通知が別のキーになり、再送で二重に配信される)
  2. `infrastructure/line/template` に、テンプレートのファイルを足す(`starting_soon.go` が見本)
  3. `infrastructure/slack/template` にも、同じように足す
  4. それぞれの `renderers` に登録する
  5. `docs/catalog/<Kind>/` に、テンプレートと例を足し、`catalog_test.go` に登録する(catalog と登録の漏れは、`TestMatchesCatalog` が見つける)
- 配信先を足す手順: `program.Destination` を足す → `infrastructure/<配信先>` に `Notifier` とテンプレートを作る → `infrastructure/sheets` の `notifiedHeaders` に通知済みの列を足す → `bootstrap` の `newTargets` に足す → catalog に足す

### インターフェース層

| パッケージ | 内容 | 状態 |
| --- | --- | --- |
| `interfaces/job` | `ROLE=scan` の Runner(ユースケースを 1 回実行して結果を返す) | MVP |
| `interfaces/api` | `ROLE=api` の Runner と HTTP ハンドラ(Webhook 受信、署名検証)。同じ `application` 層を呼ぶ | 未作成(予約) |

- ハンドラ・ランナーにビジネスロジックは書かない。入力を `application` の呼び出しに変換するだけにする
- `api` を足す場合も、`domain` / `application` は変更せず、入口のアダプタと Terraform(Cloud Run Service モジュール)を追加するだけで済むようにする

## ディレクトリ構成

```
backend/
├── cmd/notifier/
│   └── main.go                 # エントリポイント。config 読込 → ROLE の Runner を実行 → 終了コード
├── internal/
│   ├── config/                 # 環境変数の読み込み・検証(ROLE ごとの必須項目)
│   ├── bootstrap/              # 依存の組み立て(Composition Root)
│   ├── domain/
│   │   ├── program/            # Program 集約、LeadTime、Repository インターフェース
│   │   └── notice/             # 通知の種類・元のプログラム・キー(文面は持たない)
│   ├── application/
│   │   ├── port/               # Notifier、Clock などのポート
│   │   └── scan/               # scan ユースケース
│   ├── infrastructure/
│   │   ├── sheets/             # Program リポジトリの実装
│   │   ├── line/               # Notifier の実装(LINE への送信、トークンの自動発行)
│   │   │   └── template/       # 通知の文面のテンプレート(Go のファイルに直接書く。種類ごとに 1 ファイル)
│   │   ├── heroimage/          # ヒーロー画像の取り込み(port.HeroImages の実装)
│   │   ├── slack/              # Notifier の実装(Slack への投稿)と template/
│   │   └── clock/              # Clock の実装
│   ├── catalogtest/            # docs/catalog とテンプレートの一致を確かめる、テスト用の部品
│   └── interfaces/
│       ├── job/                # ROLE=scan の Runner
│       └── api/                # (将来)HTTP ハンドラ
├── Dockerfile
├── Makefile
└── go.mod
```

- すべて `internal/` 配下に置き、外部から import されないようにする(公開する API を持たないため)
- コンテナイメージは、静的ビルドしたバイナリのみを含む最小のイメージにする(`CGO_ENABLED=0`)

## テスト

| 対象 | 方法 |
| --- | --- |
| `domain` | 外部に依存しない純粋な単体テスト(時刻を固定。境界値、開始済み、通知済み、日付またぎ) |
| `application` | `Repository` / `Notifier` / `Clock` のフェイクで検証(1 件の失敗で全体が止まらないこと、二重送信しないこと) |
| `config` | `ROLE` の未設定・未知、`ROLE` ごとの必須項目の欠落が終了コード 2 になること |
| `infrastructure` | 実 API を使うインテグレーションテスト(`//go:build integration`)。dev 環境のみ |

- 開発コマンドは下記の `make` を使う。CI でも同じコマンドを使う

## 開発コマンド

`backend/Makefile`(ルートの `Makefile` からも同名で呼べる)。

| コマンド | 内容 |
| --- | --- |
| `make test` | ユニットテスト(`-race -cover -count=1`)。外部 API は叩かない |
| `make lint` | `go vet` + `golangci-lint` |
| `make integration-test` | `-tags=integration` のテスト。dev 環境の実 API を使う(ADC と環境変数が必要。prod に対しては実行しない)。環境変数 `IMPERSONATE_SERVICE_ACCOUNT` に実行用サービスアカウントを指定すると、それを借りて読む(CI はこの形) |
| `make build` | `bin/notifier` を 1 つビルド(`CGO_ENABLED=0`、`GOOS` / `GOARCH` で上書き可) |
| `make verify`(ルート) | 作業の完了前の検証。`test`・`lint`・`build`、Terraform の `fmt` / `validate`、ドキュメントと yml の検査(`scripts/verify.mjs`)を、続けて実行する |

- ローカル実行は `ROLE=scan APP_ENV=dev SPREADSHEET_ID=... LINE_CHANNEL_ID=... LINE_CHANNEL_SECRET=... go run ./cmd/notifier` のように環境変数で切り替える

## ログ・エラー

- 構造化ログ(JSON、`log/slog`)を標準出力へ。Cloud Logging に集約される。slog の既定のキー(`level` / `msg`)は Cloud Logging に認識されないため、`severity`(`ERROR` / `WARNING` / `INFO` / `DEBUG`)と `message` に置き換えて出力する(エラーだけを絞り込めるようにするため)
- すべてのログに `role`、`app_env` を付ける
- 失敗は非 0 終了で Job の失敗として記録される。アラート方法は未決(Q7、Q17)

## 未決

[00-openquestion.md](00-openquestion.md) の Q7〜Q9、Q11、Q14、Q17 に依存する。
