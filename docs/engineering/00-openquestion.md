# 00. Open Questions

未決事項の一覧。決まったら該当する設計ドキュメントに反映し、ここでは「決定」に移す。

## 未決

| ID | 質問 | 備考 |
| --- | --- | --- |
| Q7 | 実行履歴・エラーの記録先と、失敗時の検知・通知方法 | Cloud Logging / アラート など |
| Q8 | LINE 公式アカウントのプランと月間メッセージ数の上限 | broadcast は友だち数 × 配信回数で消費される。1 プログラム 1 回の配信でも、友だち数が増えると上限に近づく |
| Q9 | Webhook の要否。必要な場合、HTTP サービスを別に追加するか | broadcast なら友だちのユーザー ID の収集は不要。返信などの双方向機能を持たせる場合のみ。受ける場合は署名検証が必要で、未認証公開になる |
| Q11 | Job の実行が重なった場合の排他 | 前回の実行が長引くと次の実行と重なる。冪等性で防ぐか、排他を入れるか |
| Q14 | dev / prod 用のテストスプレッドシート・LINE チャネル(チャネル ID・チャネルシークレット)の用意 | 環境は分ける(D8) |
| Q17 | 失敗時のアラート(Cloud Monitoring)の要否と通知先 | Q7 と関連 |
| Q21 | リリース PR(`develop` → `main`)のタイトル・本文の書き方。D34 の「必ず Issue と関連付ける」「1 PR で閉じるのは 1 Issue まで」を適用するか、リリース PR は例外にするか | リリース PR は複数の変更を含むため、1 Issue に紐付けにくい。v1.0.0 のリリース PR(#1)は、プレフィックスも `Closes` もなしでマージされた。決まったら、[01-operations.md](../operations/01-operations.md) の PR の節に例外を書き、[03-release.md](../operations/03-release.md) の手順 1 は、リンクだけにする |
| Q22 | バージョン番号(`vMAJOR.MINOR.PATCH`)を、どの変更で上げるか。Milestone 名(`v1.0.1` など)との対応 | D17。SemVer とだけ書いていて、上げる基準がない。hotfix は PATCH を上げる([01-operations.md](../operations/01-operations.md) の「リリースとバージョニング」) |
| Q23 | prod を前の状態に戻す(ロールバック)手順 | 専用の手順はない。[03-release.md](../operations/03-release.md) は、問題の変更を取り消す修正を、通常のリリースか hotfix で出すとしている。イメージとインフラ(state)をどう戻すかは、検証していない |
| Q24 | リリース後に、prod の LINE へ通知が届くことを確かめる手順 | [01-operations.md](../operations/01-operations.md) のリリースフローの手順 6「prod の動作を確認する」のうち、GCP 側の状態は [03-release.md](../operations/03-release.md) の「確認」にある。LINE に届いた通知を確かめる手順は未整備。通知は友だち全員に届く(D23)ため、どの通知で確かめるかの決めが要る |
| Q25 | リリースゲートの「終わっている」に、実施せず(not planned)・重複で閉じた Issue を含めるか | 今の実装は、閉じた理由を区別せず、クローズ済みをすべて「済」に数える(PR #29)。区別するなら、`stateReason` を取得して数え分ける([04-release-gate.md](../operations/04-release-gate.md)) |
| Q26 | マイルストーンの期限は、`due_on` と説明欄のどちらを正とするか | Issue #20 は説明欄に「開始 / 期限」、Issue #22 は期限をマイルストーン自体(`due_on`)に、開始日を説明欄に、としていて食い違う。今は両方に入っていて、[04-release-gate.md](../operations/04-release-gate.md) は `due_on` を期限として書いている |
| Q27 | Issue の「具体的にやること」に、チェックボックスを使うか | [01-operations.md](../operations/01-operations.md) と Issue テンプレートは「使わない」、スキル `issue-professional` は Issue #22 の指示に従って「使う」。決まったら、どちらかを直す |
| Q28 | マイルストーン名の `<半年ごと>` が、`v1.1.x` に変わる日 | `v1.0.1` の開始は 2026-11-01([04-release-gate.md](../operations/04-release-gate.md)) |
| Q29 | 「クローズ済みの過去の Issue は、マイルストーンに紐づけない」の「過去」の範囲 | 2026-11 時点で、`v1.0.1` にはクローズ済みの Issue が入っている。紐づけたものは、ゲートで「済」に数える |

## 決定

| ID | 決定内容 | 理由 |
| --- | --- | --- |
| D1 | GAS は使わず、Cloud Scheduler + Cloud Run + Secret Manager + Sheets API で構成する | GAS トリガーの揺らぎ回避。Sheets API 直接利用で権限管理を単純化 |
| D2 | スプレッドシートの権限管理は、サービスアカウントを共有先に追加して行う | Google の権限階層をそのまま利用する要件 |
| D3 | API Gateway 相当のサービスは使わない | エンドポイントを持たないため不要(旧: Cloud Run 標準 URL + IAM) |
| D4 | サービスアカウントは Scheduler 用と Job 実行用に分ける | 最小権限 |
| D5 | Scheduler のジョブは 1 つ(5 分ごと。旧: 毎分) | 無料枠(3 ジョブ)内。起動間隔は D35 |
| D6 | 判定は「開始まで n 分以内かつ未通知」とし、ちょうど n 分前には依存しない | 起動のずれ・取りこぼしの吸収 |
| D7 | インフラは Terraform で管理し、構成は `bootstrap/` `env/{dev,prod}` `modules/` とする | 環境差分とモジュールの再利用 |
| D8 | 環境は dev / prod の 2 つに分け、それぞれ別の GCP プロジェクトにする | リソース名の衝突回避と本番の保護 |
| D9 | tfstate は ops プロジェクトの GCS バケット(bootstrap で作成)に、環境ごとの prefix で保管する | dev / prod のどちらを消しても state が失われない |
| D10 | CD は GitHub Actions + Workload Identity Federation(鍵なし)。prod は `main` のみ許可する | 鍵の漏洩リスク排除 |
| D11 | Job のイメージは Artifact Registry に置き、Terraform は差分を無視して CD が更新する | インフラとアプリのデプロイ責務の分離 |
| D12 | バックエンドは Go。Cloud Run は **Job** として使い、HTTP エンドポイントは持たない。Scheduler が Jobs API で 5 分ごとに起動する(旧: 毎分。D35) | 純粋なコンピュート業務(03-backend.md) |
| D13 | ビルドする Go バイナリ・イメージは 1 つ。切り替えは環境変数 `ROLE` に一本化し、Job でも使う(`scan` / 将来 `api`) | 配布物の一本化。将来 API を同じコードベースで追加するため |
| D14 | MVP は Scheduler → Cloud Run Job → Sheets API / LINE の構成とする | 旧 GAS 案を廃止(D1) |
| D15 | GCP プロジェクトは ops / dev / prod の 3 つに分ける。ops には state バケットのみ置く | AWS のアカウント分割に相当。VPC は使わない |
| D16 | GitHub Actions は reusable workflow(qa / deploy-backend)を `ci` と `deploy-to-*` から呼ぶ。dev は `develop` への push + 手動、prod は手動のみ(main 限定。最新の `main` の SHA を入力し、最初のジョブ `guard` が一致を検査する。Environment `prod` の承認は待たない(D36。旧: 承認あり)。Issue #18 で、`main` への push での起動をやめた) | main は prod の写し(operations/01-operations.md) |
| D17 | リリースは `main` のコミットにタグ(`vMAJOR.MINOR.PATCH`)を付け、GitHub Releases にリリースノートを書く | バージョンと変更点の追跡 |
| D18 | `main` の保護は、開発が安定した最後に掛ける予定だった(D33 で、マージ方法の固定のため、PR 必須まで前倒しした)。承認は、PR 必須のうえで、**他の人の Approve が 1 件必須**(自己承認・バイパスなし)にする。Approve できるメンバーが揃ってから設定する | 初期の開発速度を優先しつつ、安定後に品質を担保する |
| D19 | 全環境(ops / dev / prod)の課金アカウントは共通にする | 管理の簡素化 |
| D20 | バックエンドは DDD の構成(domain / application / infrastructure / interfaces / bootstrap)とし、依存は内側(domain)へ向かう一方向とする | ビジネスルールを外部サービスの事情から分離する |
| D21 | LINE のチャネルシークレットなどの秘匿情報は Secret Manager に保管し、Cloud Run が環境変数として注入する。アプリは Secret Manager API を呼ばない。使う Secret のみを注入する | 最小権限・SDK 依存の削減 |
| D22 | Terraform は GitHub Actions から実行する。デプロイ用サービスアカウントに Terraform 実行用のロールを付与し、state バケットへの権限は `bootstrap/` の `state_admins` で付与する | 手動の apply をなくす。実質管理者権限のため、prod は main 限定(Workload Identity)と、削除のガード・起動の検査で守る。Environment の承認は挟まない(D36。旧: main 限定 + 承認で守る) |
| D23 | 通知は Cloud Run(Job)から LINE Messaging API の **broadcast**(全友だちへ一斉配信)で送る。送信先の管理(ユーザー ID・グループ ID)は持たない | 友だち全員への通知が目的。ユーザー ID を集める Webhook が不要になる |
| D24 | GCP プロジェクトは `kototech-line-ops` / `kototech-line-dev` / `kototech-line-prod`、リージョンは `asia-northeast1`、state バケットは `kototech-line-notification-tfstate`(ops)。3 プロジェクトは同じ課金アカウントに紐付け済み | 作成済み(組織なし。個人アカウントのトップレベルのプロジェクト) |
| D25 | LINE のアクセストークンは**ステートレスなチャネルアクセストークン**(約 15 分)を使い、アプリ(`infrastructure/line` の認証トランスポート)が実行のたびに自動で発行・再発行する。アクセストークンは保管しない。注入するのは `LINE_CHANNEL_SECRET`(Secret Manager)と `LINE_CHANNEL_ID`(Terraform の変数) | 人手のローテーションによるミスを避ける。チャネルシークレットの再発行だけは手作業(02-infra.md) |
| D26 | 工程表は 1 行 1 プログラムの表とし、列はヘッダー名で探す(順序は自由、独自の列は無視する)。必須は `日付` `開始時刻` `プログラム名` `通知済み`、任意は `場所` `イベント名` `通知する` | 運用者が普通の表として編集でき、列の並べ替えや追加で壊れない(04-timetable-sheet.md) |
| D27 | 通知済みは、工程表の `通知済み` 列に日時(日本時間・RFC 3339)を書いて記録する。空でなければ通知済み(読めない値でも通知済みとして扱う)。再通知は、セルを空にする | 別の保管先を持たず、運用者が状態を見て直せる。LINE のリトライキーとの二重の重複防止 |
| D28 | 通知は、開始まで `NOTIFY_LEAD_MINUTES` 分以内(既定 10 分、Terraform の変数 `notify_lead_minutes`)で、開始前・未通知・`通知する` が有効なプログラムに送る。MVP の文面は固定(イベント名・プログラム名・開始時刻・場所を差し込む) | 起動のずれや取りこぼしを次回で吸収する(D6)。Flex Message 化は `docs/mocks/` で設計する |
| D29 | タイムゾーンは Asia/Tokyo 固定。日付をまたぐプログラムは、開始する日の日付で入力する | 国内のイベントが対象。日付またぎはテストで確認済み |
| D30 | LINE への通信は公式 SDK を使わず、標準 `net/http` で実装する。トークンの自動発行は `http.RoundTripper` で行う | トークンを自動で付ける仕組みを差し込みやすく、依存を増やさない |
| D31 | インテグレーションテスト(読み取りのみ)は、`deploy-to-dev` で**インフラの適用のあと**に実行する。デプロイ用サービスアカウントが、**実行用サービスアカウントを借りて**(`serviceAccountTokenCreator`。Terraform が dev のみ付与)、本番の Job と同じ主体として工程表を読む。デプロイ用アカウントには、シートを共有しない | 本番と同じ主体で確認でき、実行用アカウントへの共有漏れを検知できる。借りる権限はインフラが作るため、インフラの後に実行する。prod には付与しない(CI の侵害で本番の工程表を読まれないため) |
| D32 | 通知の文面は、Go のファイルの中の `text/template`(`infrastructure/line/template`、種類ごとに 1 ファイル)で作り、LINE に送る側(`infrastructure/line`)が、ドメインの `notice`(種類・元のプログラム・キー)を受け取って描画する。**通常はドメインに置く文面を、意図的に外へ出す** | 複数のテンプレートメッセージ(text・Flex など、送る形式が違うもの)を使うため。文面と LINE の形式はセットで変わり、ドメインに置くと形式の事情が入り込む。依存の向きは infrastructure → domain のまま |
| D33 | マージ方法を Ruleset でブランチごとに固定する: `develop` 宛て(作業ブランチからの PR)は**スカッシュのみ**、`main` 宛て(リリース PR)は**マージコミットのみ**。Ruleset でマージ方法を指定するには、PR 必須を同時に有効にする必要があるため、**フェーズ 2 に移行**し、`develop` と `main` への直 push を止めた。承認数は 0(必須ステータスチェックと、他の人の Approve は、メンバーが揃ってから) | スカッシュで作業中のコミットをまとめつつ、リリース PR はマージコミットにして、`main` と `develop` の履歴がずれないようにする |
| D34 | Issue・PR・ブランチの書き方を決める: ① Issue・PR のタイトルは、`【INFRA】【BE】【DOCS】【CORE】` のいずれかで始める ② 作業ブランチは `<種類>/<Issue番号>-<短い説明>` ③ PR は、先頭の `Closes #` で、必ず Issue と関連付ける ④ **1 PR で閉じるのは 1 Issue まで**(関わるだけなら `Ref #`) ⑤ PR の Milestone は、閉じる Issue と同じにする(Issue に無ければ、先に Issue に付ける) ⑥ PR の担当者は、作成者自身にする ⑦ レビュアーは、自動ではリクエストしない(`gh pr create` に `--reviewer` を付けない。人が必要なときに指定する) | 一覧から、領域と、どの Issue の作業かを分かるようにする。1 つの PR が複数の Issue を閉じると、変更の目的が混ざる。Milestone を Issue と揃えると、Issue と PR を同じ単位で追える。レビューをリクエストすると相手に通知が飛ぶため、自動では行わない |
| D35 | Scheduler の起動間隔は **5 分ごと**(`*/5 * * * *`、Asia/Tokyo)とする。通知は、開始の(`NOTIFY_LEAD_MINUTES` − 5)分前〜`NOTIFY_LEAD_MINUTES` 分前の間に届く(既定の 10 分なら 5〜10 分前)。許容する通知時刻のずれは、起動間隔(5 分)までとする(旧 Q6)。`NOTIFY_LEAD_MINUTES` は 5 以上にする | Cloud Run の Job は最低 1 分が課金されるため、毎分の起動は prod のみで月約 $44 かかる(目安)。5 分ごとなら約 $5(1 vCPU / 512 MiB、東京リージョン、30 日の月、無料枠は請求先アカウントで共有。公式の料金ページで 2026-11-01 に確認した。料金は変わりうるので、公式で再確認する)。D6 により、間隔を延ばしても通知を取りこぼさない |
| D36 | Environment `prod` は**承認者(Required reviewers)を設定せず、承認を待たない**(`dev` も同じ)。開発の立ち上げ期は、承認の待ち時間より開発速度を優先する(オーナーの判断、2026-11-01)。GitHub の設定は、2026-11-01 に `gh api` で確かめたとおり(`prod` も `dev` も `protection_rules` が空)で、変えない。承認なしで prod を守るのは、(1) 手動起動のみ。最新の `main` の SHA の入力と、最初のジョブ `guard` の検査(Issue #18) (2) `apply` の前の、削除・作り直しを含む計画のガード(Issue #6、PR #15。`allow_destroy` が false なら止める) (3) Workload Identity の条件で、`refs/heads/main` 以外の認証を拒否 (4) `main` への変更は PR 必須(Ruleset)。**承認を再開する条件**: 承認者が揃い、運用が安定したら、再設定を検討する(手順と、再開で変わる点は [02-infra.md](02-infra.md) の「承認を再開するとき」)。PR の Approve(D18)とは別の話。旧: Q20(承認者を設定するか。ドキュメントは「承認あり」、実際の設定は未設定で、食い違っていた) | Environment の承認は、ジョブの開始時に求められ、`plan` を見る前になる(承認の画面で `plan` の内容は分からない。GitHub の仕様に基づく説明で、このリポジトリでは承認を求められた実行がなく、実環境では未確認)ため、削除や作り直しを止める確実な手段にならない。コードで止める役は、承認ではなく、(2) のガードである。実際の設定と、docs・workflow・スキルを、「承認なし」でそろえる。守る仕組みは [02-infra.md](02-infra.md) の「prod の保護(承認なし)」に、運用の手順は [03-release.md](../operations/03-release.md) に書く |
| D37 | `main` 宛ての PR のリリース元の検査では、同じリポジトリの `hotfix/*` を対象外にする(fork は対象外にしない)。除外は**ブランチ名だけ**で決まり、`hotfix/` と名付ければ、PR の検査は通る。他の人の Approve は未設定(D18)なので、名前の使い方を Approve で補うことは、今はできていない | hotfix は `main` から切るため、head が `develop` の先頭と同一にならず、対象外にしないと、検査を必須にしたときに hotfix を出せなくなる(代案: 対象外にせず、hotfix のたびに Ruleset を一時的に編集する)。根拠: PR #27 が判断を仰ぐ点として示し、そのままマージした(個別の回答の記録はない)。必須のステータスチェックへの指定は未設定(Issue #35) |
| D38 | リリース元の検査は、`main` 宛ての PR では「head が `develop` の先頭と**同一**」、`deploy-to-prod` では「デプロイするコミットが `develop` の**履歴に含まれる**」(hotfix は D39)とする。詳細は [01-operations.md](../operations/01-operations.md) の「リリース元の検査」 | デプロイは PR の直後とは限らず、手動実行や再実行のときに `develop` が進んでいると、「同一」では検証済みのリリースまで止まる。根拠: PR の「同一」は Issue #17 の指定。デプロイの条件は、PR #27 が判断を仰ぐ点として示し、そのままマージした |
| D39 | デプロイ時の hotfix は、ブランチ名ではなく**履歴の形**で判定する(マージコミットの第 2 親の切り元が `develop` の履歴になければ、`main` から切ったブランチとみなし、警告つきで通す)。限界: `main` から切った `hotfix/` 以外の名前のブランチも通る。故意に作った履歴は見分けられない。`main` のコミットが `develop` の履歴に入る(バックマージをマージコミットにする)と、次の hotfix が失敗する | `reusable-infra-deploy` には PR の情報を読む権限(`pull-requests: read`)がなく、マージコミットのメッセージにブランチ名が入らない。根拠: PR #27 が判断を仰ぐ点として示し、そのままマージした。限界の全体は [01-operations.md](../operations/01-operations.md) の「限界」 |
| D40 | prod の起動の検査では、reusable workflow に ref(SHA)を渡さない。`guard` が「起動したコミット = 入力した SHA = `main` の先頭」を確かめ、reusable の `actions/checkout` が既定で `github.sha` を取ることで、同じコミットにする(代案: reusable に ref の入力を足して、入力 SHA を明示的にチェックアウトする) | 並行していた Issue #17 が `reusable-infra-deploy.yml` を変えるため、触らない形にした。Issue #18 の文言(「その SHA をチェックアウト」)とは手段が違う。根拠: PR #28 が判断を仰ぐ点として示し、そのままマージした。前提が崩れる場合は [02-infra.md](02-infra.md) の「CD」。GitHub Actions 上の同一性は、実行では未確認 |
| D41 | リリースゲートは、`main` 宛ての PR にコメントを 1 つ出すだけで、**常に成功**で終え、ブロックしない。対象は PR のマイルストーンの Issue で、**子 Issue を持つ親 Issue は除く**(`subIssuesSummary.total` が 1 以上)。リリース PR には、リリースするマイルストーンを設定する。閉じた理由の扱いは未決(Q25) | 情報の提示が目的で、親 Issue の完了は、子 Issue の完了で決まる。根拠: 常に成功と、親 Issue の除外は Issue #20 の指定。判定の方法とマイルストーンの運用は PR #29([04-release-gate.md](../operations/04-release-gate.md)) |
| D42 | 通知は、設定したすべての配信先へ送る(1:n。LINE は常に、Slack は `SLACK_CHANNEL_ID` を設定した環境だけ。行ごとに絞る指定は D45)。通知済みは、**配信先ごとに工程表の列を分けて**記録する(LINE は既存の `通知済み`、Slack は `Slack通知済み`)。Slack を使うのに列がなければ、送る前にスキャンを失敗させる | 1 列だけでは、片方が失敗したときに、二重配信か配信漏れになる。列を分ければ、失敗した配信先だけに送り直せる。列がないまま送ると、記録できず、実行のたびに投稿してしまう。残るリスク: Slack には LINE のリトライキーに当たる仕組みがなく、送信後に記録へ失敗すると、二重に投稿されうる(通知漏れより許容する)(Issue #44) |
| D43 | Slack へは、Bot User OAuth Token(`xoxb-`)と `chat.postMessage` で投稿する。Token Rotation は使わない。トークンは Secret Manager の `slack-bot-token` に置く | チャンネルを変数で変えられ、送信先を足しやすい(代案: Incoming Webhook は、チャンネルごとに URL の発行が要る)。Rotation を使うと、更新のたびに新しいトークンを保存する仕組みが要る(Issue #44) |
| D44 | メッセージの文面の正本を `docs/catalog/` に置く。Go のコードは同じテンプレートの写しを持ち、一致をテストで守る | 文面を、コードを読まずに確認・レビューできる。catalog はコンテナのビルドの範囲(`backend/`)の外にあり、埋め込めないため、写しとテストにする(Issue #44) |
| D45 | 配信先は、工程表の `配信先` 列に、行ごとに JSON の配列(`["line","slack"]` など)で指定する。列があるのに空欄・読めない値の行は、どこにも送らず警告する。列がない工程表は、設定済みのすべての配信先へ送る | 運用者が、再デプロイなしで、プログラムごとに決められる(オーナーの判断、2026-12-17。代案: 環境変数で環境ごとに止める、配信先ごとのチェックボックス)。JSON は、配信先が増えても列を増やさずに済む。書き損じで全友だちへ送らないよう、読めないときは送らない側に倒す。プルダウンで誤入力を防ぐ(Issue #47) |
| D46 | QA とリリースは、スキル `qa-release-professional` で進める。コマンドの正本は [03-release.md](../operations/03-release.md) のままで、スキルは順番と止まる場所だけを持つ。dev での LINE・Slack の配信確認は人が行い、その結果・`main` へのマージ・`deploy-to-prod` の起動の 3 か所で、人の返事を待つ | 手順が多く、確認漏れが起きやすい。一方、実際に届いたか・見た目が正しいかはログから分からず、prod の配信は友だち全員に届いて取り消せない。GitHub Actions は変えない(オーナーの指定で、スキルの作成に絞る)(Issue #45)。prod での配信の確認は未決(Q24) |
| D47 | 開始間近の通知は、案 C(画像つきのポスター)にする。LINE は Flex Message、Slack は Block Kit(`blocks` だけ。legacy の `attachments` は使わない)。画像の下に、プログラム名・開始時刻・場所と、「詳細を見る」のリンクを置く(旧: Q30) | オーナーの判断(2026-12-18)。比較は [05-message-design.md](05-message-design.md)。Slack の画像化(毎回、画像を描いて送る)は、検索できない・読み上げられない・実装が重いため、見送った(Issue #49) |
| D48 | ヒーロー画像は、工程表の `ヒーロー画像` 列の URL を、アプリが取得・検査し、描き直して、公開バケットに取り込んでから送る。キーは URL 全体のハッシュ。取り込みはスキャンのたびに前もって行い、通知のときは取り込み済みかを確かめるだけ。なければ既定の画像。「詳細を見る」は、設定で差し替えられる 1 つのリンク(既定は connpass のイベントページ) | 工程表の URL は、誰でも書けて、利用者に直接届くため、そのまま送らない(オーナーの指定)。URL ごとに 1 回だけ取り込み、毎回の取得を避ける。仕組みの詳細は [05-message-design.md](05-message-design.md) の「ヒーロー画像の仕組み」(Issue #49) |
