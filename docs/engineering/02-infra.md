# 02. インフラ

構成図: [../infra/architecture.png](../infra/architecture.png)

![architecture](../infra/architecture.png)

インフラリソースはすべて Terraform で管理する(`infra/terraform/`)。デプロイは GitHub Actions から行う。

## 環境

GCP プロジェクトは **ops / dev / prod の 3 つ**に分ける(プロジェクトは AWS のアカウントに近い単位)。

| プロジェクト | 用途 | 置くもの | state の prefix |
| --- | --- | --- | --- |
| ops(`kototech-line-ops`) | 運用基盤 | Terraform state の GCS バケットのみ | (バケット自体は bootstrap の state) |
| dev(`kototech-line-dev`) | 開発・検証 | アプリのリソース一式(テスト用スプレッドシート / LINE チャネル) | `env/dev` |
| prod(`kototech-line-prod`) | 本番 | アプリのリソース一式 | `env/prod` |

- dev と prod は、リソース名・Workload Identity Pool が衝突しないよう、環境ごとにプロジェクトを分ける
- ops を分けるのは、dev / prod のどちらを消しても state が失われないようにするため
- VPC は使わない(すべてマネージドサービスの API 呼び出し)。プロジェクトの分割はネットワークの分離ではなく、リソース・IAM・クォータ・課金の分離
- スプレッドシート ID、LINE チャネル(チャネル ID・チャネルシークレット)は環境ごとに別のものを使う

## ディレクトリ構成

```
infra/terraform/
├── bootstrap/          # state 用 GCS バケット(最初に 1 回だけ実行)
├── env/
│   ├── dev/            # dev 環境のルートモジュール
│   └── prod/           # prod 環境のルートモジュール
└── modules/
    ├── apis/           # API の有効化
    ├── github_oidc/    # Workload Identity Federation(GitHub Actions 用)
    ├── artifact_registry/ # コンテナイメージのリポジトリ
    ├── secret_manager/ # Secret の入れ物
    ├── cloud_run_job/  # Cloud Run Job + 実行用サービスアカウント
    ├── cloud_scheduler/# Scheduler ジョブ + Scheduler 用サービスアカウント
    └── hero_image_bucket/ # ヒーロー画像の公開バケット
```

## Terraform state

- `bootstrap/` が **ops プロジェクト**に GCS バケットを作る(バージョニング有効、公開アクセス禁止、古い世代は新しい 10 世代を残して削除)
- `env/*` はこのバケットを backend に使う。prefix で環境を分ける(`env/dev`, `env/prod`)
- 別プロジェクトのバケットでも、IAM で許可すれば読み書きできる。`bootstrap/` の `state_admins` に、Terraform を実行する主体(人の Google アカウント、CI から実行する場合はデプロイ用サービスアカウント)を指定し、バケットへの `roles/storage.objectAdmin` を付与する
- 実行時のアプリ(Cloud Run Job など)は state を使わない
- `bootstrap/` 自身の state はローカル(コミットしない)
- バケット名はグローバルで一意。`bootstrap/variables.tf` と `env/*/backend.tf` の値を揃える(backend は変数を使えないため直書き)

### 初回セットアップ手順

1. ~~ops / dev / prod の GCP プロジェクトを作成し、共通の課金アカウントを紐付ける~~(済)
2. ~~`bootstrap/` で `terraform apply`(ops に state バケットを作成し、自分のアカウントに権限を付与)~~(済。バケット `kototech-line-notification-tfstate`、`asia-northeast1`)
3. `env/dev` で `terraform init` → `apply`(人が手元の権限で実行。OIDC ができるまで CI は使えない)
4. 出力された値(`workload_identity_provider`、`deployer_service_account`、`artifact_registry_repository_url`)を GitHub Actions に設定
5. LINE のチャネルシークレット(`line-channel-secret`)の**本物の値**を、環境ごとに別の version として登録する。アクセストークンは保管せず、アプリが `LINE_CHANNEL_ID`(Terraform の変数 `line_channel_id`)とシークレットから、実行のたびにステートレスなトークンを発行する。Terraform は Secret の入れ物と、**初回のための**仮の version(`CHANGE_ME`)だけを作る(version が 0 件だと Cloud Run Job を作成できないため)。値は state に残さないよう Terraform 外から登録する(`printf %s "<値>" | gcloud secrets versions add line-channel-secret --data-file=- --project=<プロジェクト ID>`)。Cloud Run が環境変数として注入するため、アプリは Secret Manager の API を呼ばない
   - 本物の値を登録したら、`env/<環境>/main.tf` の `module "secret_manager"` の `placeholder_secret_ids` から、その Secret を外して(空のリスト `[]` にして)`apply` する。仮の version がコードから外れ、Terraform は破棄するだけで、作らなくなる。外さないと、リソースの作り直し(`-replace`、`tainted` など)で `CHANGE_ME` が新しい version として作られて `latest` になり、本物の値を上書きする
   - **登録が先、外すのが後**。先に外すと、唯一の version(`CHANGE_ME`)が破棄されて、version が 0 件になる(破棄した version は戻せない)。事前に確かめる(値は読まない)
     - `gcloud secrets versions list line-channel-secret --project=<プロジェクト ID>` で、**仮の version(CREATED が最も古い、通常は version 1)より後に作られた `enabled` の version が 1 件以上ある**こと。一覧は番号・状態・作成日時だけで、仮の version と本物は区別できない。version が 1 件だけなら、それは仮の version なので、外さない
     - `plan` で破棄されるのが、仮の version の 1 件(上の一覧で最も古い番号)だけで、Secret・Job・IAM に差分がないこと
   - 仮の version が要るのは、Secret に version がない間だけ(新しい環境の初回の `apply`、新しい Secret を足すとき)。そのときだけ、**その Secret の ID だけ**を `placeholder_secret_ids` に入れる。本物の値がある Secret を入れると、仮の version が新しい `latest` になり、上書きされる
   - この設定で守れるのは、「Secret はそのままで、version だけが作り直される」場合(手動の `-replace`、`tainted` など)に限る。Secret 自体が破棄・作り直されると、version はすべて消える。Secret の ID は変わらないため、Job や IAM に差分は出ず、`apply` は**黙って成功して**、version が 0 件の Secret が残る(失敗に気づくのは、Scheduler が Job を実行するとき)。`apply` の前に plan で `google_secret_manager_secret` の `destroy` / `replace` が含まれないかを読む
6. 出力された `runtime_service_account` のメールを、工程表スプレッドシートの共有先(編集者)に追加
   - デプロイ用サービスアカウントには、**共有しない**。インテグレーションテストは、デプロイ用アカウントが実行用アカウントを借りて(Terraform が dev のみ、`serviceAccountTokenCreator` を付与)、実行用アカウントとして読むため(D31)
7. 最初のデプロイ後、Environment の variable `SCHEDULER_PAUSED` を `false` にして、`deploy-to-*` を再実行する(Scheduler を有効化)
8. prod も同様に実施
9. GitHub Actions から Terraform を実行するため、dev / prod のデプロイ用サービスアカウント(`github-deployer@<プロジェクト ID>.iam.gserviceaccount.com`)を `bootstrap/` の `state_admins` に追加して再適用する(state バケットへの読み書き権限)

### Slack の有効化(環境ごと)

Slack へも配信するときの手順。**順番を守る**(トークンの登録や列の追加より先に `SLACK_CHANNEL_ID` を設定すると、デプロイやスキャンが失敗し、LINE への通知も止まる)。

前提: Slack アプリに `chat:write` があり、Bot が送信先のチャンネルに参加している。Token Rotation は無効にする(有効だとトークンが期限切れになる)。

1. Secret `slack-bot-token` の入れ物が、`apply` 済みであることを確かめる(値がなくても、使わない環境の Job には影響しない)
2. Bot User OAuth Token(`xoxb-`)を登録する。値が履歴に残らないよう、入力を求める形にする

   ```
   read -rsp 'Bot Token: ' T && printf %s "$T" | gcloud secrets versions add slack-bot-token --data-file=- --project=<プロジェクト ID>; unset T
   ```

3. 工程表の 1 行目に、見出し `Slack通知済み` の列を足す([04-timetable-sheet.md](04-timetable-sheet.md))
4. GitHub の Environment variable `SLACK_CHANNEL_ID` に、チャンネル ID を設定する
5. `deploy-to-*` を実行する。Terraform が、チャンネル ID とトークンを Job に渡す

- やめるとき: `SLACK_CHANNEL_ID` を消して、`apply-to-*` を `allow_destroy: true` で実行する。実行用サービスアカウントから Secret の参照権限を外す(削除を含む)ため、通常のデプロイでは、削除のガードが止める
- トークンを作り直したとき: 手順 2 だけを行う。次の起動から使われる

## モジュール

| モジュール | 作成するもの | 主な入力 |
| --- | --- | --- |
| `apis` | 必要な API の有効化 | `project_id` |
| `github_oidc` | Workload Identity Pool / GitHub Provider / デプロイ用サービスアカウント / 権限付与 | `github_repository`, `allowed_ref`, `deployer_roles` |
| `artifact_registry` | Docker リポジトリ(直近 10 世代を残す) | `name`, `keep_count` |
| `secret_manager` | Secret の入れ物と、初回のための仮の version(本物の値は含まない) | `secret_ids`, `placeholder_secret_ids` |
| `cloud_run_job` | Cloud Run Job / 実行用サービスアカウント / Secret 参照権限 | `name`, `env_vars`, `secret_env_vars`, `timeout`, `max_retries` |
| `hero_image_bucket` | ヒーロー画像の公開バケット(誰でもオブジェクトを読める。一覧は不可)と、実行用サービスアカウントの作成・読み取りの権限 | `name`, `writer_service_account`, `retention_days` |
| `cloud_scheduler` | Scheduler ジョブ / Scheduler 用サービスアカウント / Job の invoker 権限 | `job_name`, `job_location`, `schedule`, `paused` |

## 認証・権限

| 経路 | 方式 |
| --- | --- |
| GitHub Actions → GCP | Workload Identity Federation(鍵なし)。Provider の条件で対象リポジトリのみ許可。prod は `refs/heads/main` のみ許可。アプリのデプロイと **Terraform の実行**の両方に、同じデプロイ用サービスアカウントを使う |
| Scheduler → Cloud Run Job | Cloud Run Jobs API(`jobs/<name>:run`)を OAuth で呼ぶ。Scheduler 用サービスアカウントにだけ、その Job への `roles/run.invoker` を付与。Job には公開エンドポイントがない |
| Cloud Run → Sheets API | Cloud Run 実行用サービスアカウント。工程表スプレッドシートをこのメールに共有(Drive の共有のため Terraform 管理外) |
| Cloud Run → Slack | Bot User OAuth Token(Secret `slack-bot-token`)。`SLACK_CHANNEL_ID` を設定した環境だけ、Job に渡す |
| Cloud Run → Cloud Storage | ヒーロー画像のバケットにだけ、`objectCreator` と `objectViewer`(上書き・削除はしない) |
| Cloud Run → Secret Manager | 実行用サービスアカウントに、参照する Secret への `secretAccessor` のみ付与 |

サービスアカウントは用途ごとに分ける。

| サービスアカウント | 用途 |
| --- | --- |
| `github-deployer` | GitHub Actions のデプロイ |
| `line-notifier-scan-runtime` | Cloud Run Job の実行 |
| `line-notifier-scan-scheduler` | Scheduler から Job を起動する |

## Cloud Run Job

- HTTP エンドポイントを持たない。Scheduler に起動され、処理して終了する純粋なコンピュート
- イメージ(Go バイナリ)は 1 つ。役割は環境変数 `ROLE` で切り替える(`scan` の Job は `ROLE=scan`。[03-backend.md](03-backend.md))。役割を増やす場合は、同じイメージを使う Job を追加する
- 将来 API を追加する場合は、同じイメージを `ROLE=api` で動かす Cloud Run Service のモジュールを追加する
- タイムアウトは 300 秒、再試行は 0(定期実行のため、次回の実行で拾う)。1 回の実行は 1 タスク
- イメージは Terraform では管理しない(`ignore_changes`)。初期値は placeholder で、GitHub Actions が更新する
- `deletion_protection` は prod のみ有効
- 起動時間(コンテナの立ち上げ)が毎回かかる。許容する通知時刻のずれは、起動間隔(5 分)まで(D35)

## Cloud Scheduler

- 5 分ごと(`*/5 * * * *`、Asia/Tokyo)、Cloud Run Jobs API で `line-notifier-scan` を起動する
- 起動間隔は、モジュールの変数 `schedule` で変える。Job は最低 1 分が課金されるため、間隔を短くすると費用が増える(目安: prod のみで、5 分ごとは月約 $5、毎分は月約 $44。料金は変わりうるので、公式で確認する。D35)
- 再試行しない(次の実行で拾う。重複は backend の冪等性で防ぐ)
- 前の実行が長引くと、次の実行と重なる。排他は backend 側で担保する(Q11)
- 初回デプロイ前は、Job のイメージが placeholder のため、`scheduler_paused = true`(既定)で一時停止しておき、最初のデプロイ後に Environment の variable `SCHEDULER_PAUSED` を `false` にして再デプロイする
- ジョブは環境ごとに 1 つ。課金アカウントは全環境で共通(D19)で、Scheduler の無料枠(3 ジョブ/課金アカウント)は dev と prod で合算されるが、現状は 2 ジョブなので収まる。ジョブを増やす場合は残り 1 つになる点に注意

## CD(GitHub Actions)

ワークフローは `.github/workflows/` に置く(GitHub の仕様で、reusable workflow は `.github/actions/` ではなくここに置く必要がある)。

| ファイル | 役割 | トリガー |
| --- | --- | --- |
| `ci.yml` | QA のみ(`make verify` と同じ範囲) | PR の作成・コミットの追加・開き直し(毎回)、手動 |
| `reusable-qa.yml` | backend の `make test` / `make lint` / `make build`、Terraform の `fmt` / `validate`、ドキュメントと yml の検査(`scripts/verify.mjs`) | 他から呼び出し |
| `reusable-integration-test.yml` | インテグレーションテスト(`make integration-test`)。**実行用サービスアカウントを借りて**、実際の工程表を読めることを確認する(読み取りのみ) | 他から呼び出し |
| `reusable-infra-deploy.yml` | Terraform の `init` → `validate` → `plan` → **変更の有無の判定**(変更がなければ `apply` を飛ばす)→ **削除のガード** → `apply`(`apply: false` で plan のみ。`allow_destroy: true` で削除を許可)。`check_release_source: true`(`deploy-to-prod` だけが指定)なら、認証の前に**リリース元の検査** | 他から呼び出し |
| `reusable-deploy-backend.yml` | **前回デプロイしたコミットとの差分の判定**(`backend/` に差分がなければ、以降を飛ばす)→ イメージのビルド → Artifact Registry へ push → Cloud Run Job のイメージ更新 | 他から呼び出し |
| `deploy-to-dev.yml` | QA → インフラ(Terraform)→ **インテグレーションテスト** → アプリのデプロイ | `develop` への push、手動(任意のブランチ) |
| `deploy-to-prod.yml` | **起動の検査(`guard`)**→ QA → インフラ(Terraform)→ アプリのデプロイ | 手動のみ。最新の `main` の SHA を入力する。`main` 以外は拒否 |
| `apply-to-dev.yml` | **インフラ(Terraform)だけ**を適用する。QA とアプリのデプロイはしない。`apply` を false にすると plan だけ。`allow_destroy` を true にすると、削除を含む計画も適用する | 手動のみ(任意のブランチ) |
| `apply-to-prod.yml` | 同上(prod)。最初に起動の検査(`guard`)。`main` 以外は拒否。Environment `prod` の承認は待たない(D36) | 手動のみ。最新の `main` の SHA を入力する |
| `check-release-source.yml` | **リリース元の検査**(job 名 `release-source`) | `main` 宛ての PR |
| `release-gate.yml` | **リリースゲート**。PR のマイルストーンの Issue の状況を、PR のコメントに示す | `main` 宛ての PR |

`develop` で検証したものだけを prod に出すための検査と、リリース前の確認のための表示は、次のとおり。

| 仕組み | 起動条件 | 何を見るか | 失敗したときの扱い |
| --- | --- | --- | --- |
| `release-source`(PR) | `main` 宛ての `pull_request`(`opened` / `synchronize` / `reopened` / `ready_for_review` / `edited`) | PR の head の先頭のコミットが、`develop` の先頭と同一か。同じリポジトリの `hotfix/*` は対象外(D37・D38) | チェックが失敗する。取得できないときも失敗にする。**必須のステータスチェックには未設定**のため、失敗してもマージは止まらない(Issue #35) |
| リリース元の検査(デプロイ) | `deploy-to-prod` の `infra` ジョブ(認証の前)。`apply-to-prod` では動かない | デプロイするコミットが、`develop` の履歴に含まれる内容か(hotfix のマージは、履歴の形で見て通す。D38・D39) | `infra` が失敗し、認証・`plan`・`apply` と `deploy` は動かない。prod は変わらない |
| `release-gate` | `main` 宛ての `pull_request`(`opened` / `reopened` / `synchronize` / `edited` / `milestoned` / `demilestoned`) | PR のマイルストーンの Issue が終わっているか(D41) | 常に成功で終え、何もブロックしない。取得やコメントの失敗は、警告にする |

- 判定の場面の表、限界、直し方は [../operations/01-operations.md](../operations/01-operations.md) の「リリース元の検査」、ゲートの動きは [../operations/04-release-gate.md](../operations/04-release-gate.md)
- `main` 宛ての PR の 2 つの workflow は、GitHub Actions 上の実行では未確認(最初の `main` 宛ての PR で確かめる)
- ブランチ運用は [../operations/01-operations.md](../operations/01-operations.md) を参照
- 認証は Workload Identity Federation(鍵なし)。prod は、Provider の条件でも `refs/heads/main` 以外を拒否する
- **prod は手動起動のみ。起動の検査(`guard`)**: `deploy-to-prod` と `apply-to-prod` は、`push` では起動しない。入力 `sha`(必須)に、最新の `main` の先頭のコミットの SHA を入れて起動する。起動は、`main` へのマージのあとに行う。最初のジョブ `guard`(composite action `.github/actions/check-main-sha`)が、次の 4 つをすべて確かめ、1 つでも満たさなければ失敗して、続くジョブを動かさない。手順は [../operations/03-release.md](../operations/03-release.md)

  ```
  gh workflow run deploy-to-prod.yml --ref main -f sha=<最新の main の SHA>
  gh workflow run apply-to-prod.yml --ref main -f sha=<最新の main の SHA>
  ```

  1. 起動した ref が `refs/heads/main`(`--ref main` を付ける。省略すると、既定ブランチ `develop` で動こうとして、失敗する)
  2. 入力 `sha` が 40 桁の 16 進(大文字小文字は同一視。短縮した SHA、前後の空白・改行は不可)
  3. 入力 `sha` が、いまの `main` の先頭と一致する。先頭は、チェックアウト済みのものではなく、`guard` の実行時に GitHub の API(`git/ref/heads/main`)で取得する。取得に失敗したり、読めない値が返ったりしたときは、通さずに失敗する
  4. 起動したコミット(`github.sha`)が、同じ先頭と一致する
- **デプロイ / 適用されるのは、入力した SHA のコミット**(`reusable-*.yml` に SHA を渡す入力はなく、次の同一性に頼る。D40。実行での確認は未実施)
  - 確認できたこと: `actions/checkout`(v4.2.2)は、`ref` を指定しない同一リポジトリのとき、`github.context.sha`(起動したイベントの SHA)を取得する(`src/input-helper.ts`)。続くジョブが呼ぶ `reusable-*.yml` の `actions/checkout` は、`ref` を指定していない。公式は、呼ばれた側のワークフローについて、「the `github` context is always associated with the caller workflow」と書く([Reusing workflow configurations](https://docs.github.com/en/actions/reference/workflows-and-actions/reusing-workflow-configurations))
  - 推論(公式に名指しの記述なし): 呼ばれた側の `github.sha` と、`actions/checkout` が読む値は、起動した側の `github.sha` と同じ。`github.sha` は起動した時点で固定され、途中で `main` が進んでも変わらない
  - `guard` が `github.sha` = 入力 `sha` = `main` の先頭を確かめるので、取得されるのは入力 `sha` のコミットになる。最初のリリースで、`infra` と `deploy` の `actions/checkout` が取得したコミットが入力 `sha` と同じであることを、実行のログで確かめる([../operations/03-release.md](../operations/03-release.md) の「最初の起動で確かめること」)
- **同一性が成り立たなくなる場合**:
  - `guard` のあとに `main` が進んだとき: 続くジョブは、入力 `sha` のコミットを使い続ける。入力した SHA は出るが、最新の `main` ではなくなる。実行の途中では、検査し直さない。最新の `main` を出すときは、古い実行は `apply` が始まる前にキャンセルし、新しい SHA で `apply: false`(plan のみ)の実行からやり直す
  - 失敗したジョブだけの再実行(`gh run rerun <ID> --failed`): 再実行されるのは、失敗したジョブと、それに依存するジョブ([Re-run failed jobs](https://docs.github.com/en/rest/actions/workflow-runs) の説明)。成功済みの `guard` は再実行されないので、`main` が進んでいても検査し直さない。`main` が進んでいないことを確かめてから使う
  - 全ジョブの再実行(`gh run rerun <ID>`): `guard` も再実行される。`github.sha` は元の実行と同じ([Re-running workflows and jobs](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs))なので、`main` が進んでいれば失敗する。入力 `sha` が元の実行と同じ値で渡されるかは、未確認。渡されなければ、形式の検査で失敗する(安全側)。そのときは、新しい SHA で `apply: false`(plan のみ)の実行からやり直す
  - 起動した ref のワークフロー定義が使われる: `guard` を外した別ブランチの定義は、`guard` では止まらない。止めるのは、prod の Workload Identity の条件(`refs/heads/main` 以外の認証を拒否)
  - `reusable-infra-deploy.yml` や `reusable-deploy-backend.yml` の `actions/checkout` に `ref:` を足したとき: `guard` を通っても、別のコミットが使われうる。足すなら、入力 `sha` を渡して明示的にチェックアウトする形にし、この同一性への依存をなくす。この前提を守る自動の検査は、今はない(`scripts/verify.mjs` への追加は未実施)
- 接続情報は、GitHub の **Environment**(`dev` / `prod`)の variables から読む。値は Terraform の出力

| Environment variable | 値の出どころ |
| --- | --- |
| `WORKLOAD_IDENTITY_PROVIDER` | 出力 `workload_identity_provider` |
| `DEPLOYER_SERVICE_ACCOUNT` | 出力 `deployer_service_account` |
| `RUNTIME_SERVICE_ACCOUNT` | 出力 `runtime_service_account`(**dev のみ**。インテグレーションテストが借りるサービスアカウント) |
| `ARTIFACT_REGISTRY_REPOSITORY_URL` | 出力 `artifact_registry_repository_url` |
| `CLOUD_RUN_JOB_NAME` | 出力 `cloud_run_job_scan` |
| `GCP_PROJECT_ID` | その環境の GCP プロジェクト ID(Terraform の `project_id`) |
| `REGION` | `asia-northeast1` など(未設定なら `asia-northeast1`) |
| `LINE_CHANNEL_ID` | その環境で使う LINE チャネルの ID(Terraform の `line_channel_id`) |
| `SPREADSHEET_ID` | その環境の工程表のスプレッドシート ID(Terraform の `spreadsheet_id`。dev ではインテグレーションテストも読む) |
| `SLACK_CHANNEL_ID` | 通知を投稿する Slack のチャンネル ID。任意で、未設定なら Slack へは配信しない(Terraform の `slack_channel_id` → Job の環境変数 `SLACK_CHANNEL_ID`。dev ではインテグレーションテストも読む) |
| `FALLBACK_HERO_IMAGE_URL` | ヒーロー画像がないときの、既定の画像の URL。任意で、未設定ならアプリの既定値(Terraform の `fallback_hero_image_url`) |
| `DETAIL_URL` | 通知の「詳細を見る」のリンク先。任意で、未設定ならアプリの既定値(Terraform の `detail_url`) |
| `NOTIFY_LEAD_MINUTES` | 開始の何分前から通知するか(1〜1440)。任意で、未設定なら `10`(Terraform の `notify_lead_minutes` → Job の環境変数 `NOTIFY_LEAD_MINUTES`) |
| `SCHEDULER_PAUSED` | Scheduler を一時停止するか。未設定なら `true`。最初のデプロイ後に `false` にする |
| `APP_ENV` | インテグレーションテスト用(dev のみ) |

- 変数の値の前後に空白があると、別の値として扱われる(prod の `GCP_PROJECT_ID` で実際に起きた)。`reusable-infra-deploy` / `reusable-deploy-backend` / `reusable-integration-test` は、`checkout` の直後に composite action `.github/actions/check-vars` で全変数を検査し、前後に空白や目に見えない文字(ゼロ幅スペース・BOM)のある変数名を示して失敗する。検査が出力するのは変数名と場所だけだが、全変数の値を `with:` / `env:` で渡すため、Actions のログ(このリポジトリは公開)には値が表示される。variables には秘匿情報を入れない(秘匿情報は Secret Manager)
- Environment `prod` に承認者(Required reviewers)は設定せず、承認を待たない(`dev` も同じ。D36)。ワークフローの `environment` の指定は、その Environment の variables を読むために残している。承認なしで prod を守る仕組みは、下の「prod の保護(承認なし)」にまとめた
- イメージは `<リポジトリ URL>/notifier:<コミット SHA>` でタグ付けする。Job の環境変数・Secret は Terraform の管理で、CD はイメージだけを更新する
- **デプロイの要否は、差分の機械的な検出で決める**(コミットのメッセージなどには頼らない)。backend は、Job のイメージのタグ(前回デプロイしたコミット)と今のコミットの `backend/` の差分、インフラは、`plan` の変更の有無。判定できないときは、デプロイする。詳細は [../operations/01-operations.md](../operations/01-operations.md) の「差分がないときの動き」
- Terraform は GitHub Actions から実行する(D22)。`reusable-infra-deploy.yml` が `plan` の結果を保存し、**そのプランをそのまま `apply`** する。`plan` の内容はジョブのサマリに出力される
- **削除のガード**: `plan` の後、`apply` の前に、`terraform show -json` から、`delete` を含む変更(作り直しの `replace` を含む)の**リソースのアドレスとアクションだけ**を取り出す(`plan` の値は機密を含みうるため、出力しない)。1 件でもあり、入力 `allow_destroy`(既定 `false`)が `false` なら、`apply` を止めてジョブを失敗させ、一覧をステップサマリに出す。`apply: false`(plan のみ)のときは、失敗させず、警告として一覧を出す
- `allow_destroy` は、`apply-to-dev` / `apply-to-prod` の手動実行の入力で、既定は `false`。`deploy-to-dev` / `deploy-to-prod` は渡さない(常に `false`)ため、削除を含む計画では、デプロイがインフラの段階で止まる。意図した削除は、`apply` を false にして一覧を確かめてから、`apply-to-*` を `allow_destroy` を true にして実行する(`apply-to-prod` は、最新の `main` の SHA(`sha`)も入力する)。削除や作り直しが起きたときの復旧は [../operations/02-recovery.md](../operations/02-recovery.md)
- Terraform の変数(`project_id` など)は、tfvars をコミットしないため、Environment の variables を `TF_VAR_*` として渡す
- 変数の形式は、`variables.tf` の `validation` で検査する(`project_id`・`region`・`spreadsheet_id`・`line_channel_id`・`slack_channel_id`・`fallback_hero_image_url`・`detail_url`・`github_repository`・`notify_lead_minutes`。`bootstrap` は `state_bucket_name`・`state_admins` も)。Environment の variables の前後に空白が入ると、`plan` がエラーで失敗し、`apply` まで進まない(`project_id`・`region` は provider の設定に使うため、リソースの計画より前に止まる)。エラーメッセージが、確認する GitHub 変数の名前を示す
- `deploy-to-*` の順序は **QA → インフラ → アプリのデプロイ**。Cloud Run Job や Artifact Registry を Terraform が先に作ってから、イメージを更新する
- 承認を待たないので、`deploy-to-prod` は、`guard` と `qa` が通ると、`infra` と `deploy` が続けて自動で進む。`apply-to-prod` は、`guard` が通ると、`infra` が進む
- **既知の制約(`plan` を見てから `apply` を止める仕組みはない)**: 承認がないので、`infra` ジョブは、`plan` のあと、そのまま `apply` に進む。`plan` の中身(削除・作り直しの有無)を見て止めるのは削除のガード(上記)だけで、削除・作り直しを含まない作成・更新は止まらない(変数の前後の空白は `check-vars` と `variables.tf` の `validation` が、入力 `sha` の不一致は `guard` が、`apply` の前に止める)。`plan` を読んでから適用するには、運用で、先に `apply-to-prod` を `apply: false`(plan のみ)で実行し、ステップサマリを読む([../operations/03-release.md](../operations/03-release.md))。本番の実行は `plan` をやり直すので、plan のみの実行のあとに、GitHub の変数や prod の実体が変わると、計画も変わりうる
- **既知の制約(起動後に検査し直さない)**: `guard` が検査するのは、起動の直後の 1 回だけ。`infra` が始まるまでに、`qa` の所要時間のぶん空く。そのあいだに `main` が進むと、古い `sha` のコミットが、新しい実行のあとに適用されて、prod が巻き戻りうる。失敗したジョブだけの再実行(`gh run rerun <ID> --failed`)でも、成功済みの `guard` は再実行されないので、同じ。この制約は受け入れ、運用で補う(`main` が進んだら、古い実行は `apply` が始まる前にキャンセルし、新しい SHA で `apply: false`(plan のみ)の実行からやり直す。[../operations/03-release.md](../operations/03-release.md))
- **コードで塞ぐ案(未実施)**: `reusable-infra-deploy.yml` と `reusable-deploy-backend.yml` の `actions/checkout` の直後に、`environment` が `prod` のときだけ、`./.github/actions/check-main-sha` を `sha: ${{ github.sha }}` で呼ぶ。`guard` のあとのジョブの中で動くので、`qa` のあいだに `main` が進んでいれば失敗し、`--failed` の再実行でもそのジョブは検査し直される
- PR 上での `plan` は未実装(`ci.yml` には含めていない)。`reusable-infra-deploy.yml` の `apply: false` で追加できる

### prod の保護(承認なし)

Environment `prod` は承認を待たない(D36。2026-11-01 に `gh api` で確かめた: `prod` も `dev` も `protection_rules` が空)。承認の代わりに、次の仕組みで prod を守る。

| 仕組み | 止めるもの | 実装 |
| --- | --- | --- |
| 1. 手動起動のみ + 起動の検査(`guard`) | `main` への push による意図しない反映。古い・誤った SHA、`main` 以外からの起動 | `deploy-to-prod` と `apply-to-prod` は `workflow_dispatch` のみ。入力 `sha` を最初のジョブ `guard` が検査する(上の「prod は手動起動のみ」) |
| 2. 削除のガード | 削除・作り直しを含む計画の `apply` | `reusable-infra-deploy.yml`。`allow_destroy` が `false`(既定。`deploy-to-prod` は渡さない)なら、`apply` の前に止める(上の「削除のガード」) |
| 3. Workload Identity の条件 | `main` 以外の ref からの、prod への認証 | `modules/github_oidc` の `allowed_ref`。prod は `refs/heads/main`(「認証・権限」) |
| 4. `main` への変更は PR 必須 | `main` への直 push | Ruleset `protect-main`([../operations/01-operations.md](../operations/01-operations.md) の「ブランチ保護(Ruleset)」) |

- 加えて、`deploy-to-prod` の `infra` ジョブは、デプロイするコミットが `develop` で検証済みかを、認証より前に検査する(うっかりを防ぐ検査。[../operations/01-operations.md](../operations/01-operations.md) の「リリース元の検査」)
- 運用で補う: 起動の前に、`apply-to-prod` を `apply: false` で実行して計画を読む。起動したあとは、`apply` が始まる前なら、実行をキャンセルして止められる(始まったあとは止めない)。ただし、実行中の画面で `plan` を読んでから止めることは当てにしない(`plan` のサマリが出てから `apply` が始まるまでに、人が待つステップはない)。計画の確認は、起動の前に済ませる。手順は [../operations/03-release.md](../operations/03-release.md) の「起動した実行を止める」
- **限界**: 承認がないので、リポジトリの書き込み権限がある人は、PR のマージと起動だけで、他の人の確認なしに prod へ反映できる(PR の Approve は必須にしていない。メンバーが揃ってから設定する。D18)。1 と 2 は、誤りを防ぐ検査で、意図した操作は止めない。`.github/` を書き換える PR をマージすると、検査そのものを書き換えられる。`.github/` の差分は、リリースの事前確認で中身まで読む([../operations/03-release.md](../operations/03-release.md))

### 承認を再開するとき

承認者が揃い、運用が安定したら、Environment `prod` に承認者を設定して、承認を再開できる(D36)。**この節の手順と、下の「再開すると、次の点が変わる」は、GitHub の仕様の説明に基づく案で、実環境では確かめていない(未確認)。このリポジトリでは、承認を設定した実行がない**。

1. GitHub のリポジトリで、Settings > Environments > `prod` を開く
2. Deployment protection rules の **Required reviewers** を有効にし、承認者(ユーザーまたはチーム)を追加する。起動する人とは別の人を含める。起動した人自身の承認を許さない設定(Prevent self-review)があれば、有効にする
3. Save protection rules で保存する
4. 設定を読み取りで確かめる。`protection_rules` に `required_reviewers` が入る

   ```
   gh api repos/{owner}/{repo}/environments/prod --jq '.protection_rules'
   ```

5. D36 を更新し(旧の記述を残し、再開の日付と理由を書く)、Issue #32 で「承認なし」に直した記述を、「承認あり」に戻す。対象は docs・workflow のコメント・スキル。`git log --grep='Closes #32'` で見つかるマージコミットの差分が、直した箇所の一覧になる

再開すると、次の点が変わる(以下も、GitHub の仕様に基づく説明で、このリポジトリでは承認を求められた実行がなく、未確認)。

- 承認は**ジョブごと**に求められる。`deploy-to-prod` は `infra` と `deploy` で 2 回、`apply-to-prod` は 1 回。`apply: false`(plan のみ)の実行も承認を求められる(`apply` しないので、承認してよい)
- 承認はジョブの開始時に求められ、`plan` を見る**前**になる。承認の画面で `plan` は見えない。承認の前に見るのは、実行の種類(ジョブ名 `terraform (plan)` か `terraform (plan / apply)`)、`allow_destroy`、GitHub の変数の値。承認の前に `plan` を読める形にするには、承認を挟まない plan 専用の Environment を別に用意する案がある。Environment の variables は Environment ごとなので、同じ値をもう 1 組持つことになる(未実施)
- `guard` の検査から `infra` が始まるまでに、`qa` の所要時間に加えて、承認を待つ時間が空く。その間に `main` が進むと、古い SHA のコミットが適用されうる範囲が広がる。迷ったときは、承認せずに実行をキャンセルして、新しい SHA で起動し直す
- デプロイのリリース元の検査は、`infra` ジョブの中にあるため、承認のあとに動く

## デプロイ用サービスアカウントの権限

GitHub Actions 用の `github-deployer` には、プロジェクトレベルで次のロールを付与する(`modules/github_oidc` の変数 `deployer_roles` / `terraform_roles`)。

| 用途 | ロール |
| --- | --- |
| アプリのデプロイ | `roles/run.admin`、`roles/artifactregistry.writer`、`roles/iam.serviceAccountUser` |
| Terraform: API の有効化 | `roles/serviceusage.serviceUsageAdmin` |
| Terraform: Workload Identity | `roles/iam.workloadIdentityPoolAdmin` |
| Terraform: サービスアカウント | `roles/iam.serviceAccountAdmin` |
| Terraform: プロジェクトの IAM | `roles/resourcemanager.projectIamAdmin` |
| Terraform: Artifact Registry | `roles/artifactregistry.admin` |
| Terraform: Secret Manager | `roles/secretmanager.admin` |
| Terraform: Cloud Scheduler | `roles/cloudscheduler.admin` |
| Terraform: ヒーロー画像のバケット | `roles/storage.admin` |
| state バケット(ops プロジェクト) | `roles/storage.objectAdmin`(`bootstrap/` の `state_admins` で付与) |

注意:

- `projectIamAdmin` や `serviceAccountAdmin` を持つため、**実質的にプロジェクトの管理者権限**になる。dev は任意のブランチから手動デプロイできるが、prod は Provider の条件で `refs/heads/main` に限定する。Environment `prod` の承認は挟まない(D36。守る仕組みは「CD」の「prod の保護(承認なし)」)
- `secretmanager.admin` は Secret の値を読む権限(`versions.access`)も含む。値を読めない専用のカスタムロールに絞る案は、必要になったら検討する
- prod の Workload Identity は `refs/heads/main` のみ許可するため、**PR 上では prod の `terraform plan` は実行できない**(dev は可能)。prod の plan / apply は、`main` へのマージ後に、手動で起動して行う(最新の `main` の SHA を入力)
- `terraform apply` で Workload Identity Pool・サービスアカウント・IAM 自体を変更すると、実行中の認証を壊す恐れがある。変更時は plan の差分を必ず確認する
- このロールは、`github-deployer` 自身の `apply` で付与する。付与したロールを同じ `apply` で使うリソース(ヒーロー画像のバケットなど)は、`depends_on` で `module.github_oidc` を待つ。待たないと、付与と作成が同時に始まり、作成が 403 で失敗する(#54。dev で起きた)
- `depends_on` が保証するのは順序だけで、IAM の付与から反映までの遅延は待たない。ロールを足した初回の `apply` が 403 で失敗したら、再実行する(冪等)。反映を待つ仕組み(`time_sleep` など)はコードに持たない(1 回きりの移行のために、state に残るリソースを作らない)

## 未実施・未決

- Terraform は `validate` まで確認済みで、`plan` / `apply` は未実行
- PR 上での `terraform plan`(prod は Workload Identity の条件で不可。dev のみ可能)
- 通知失敗のアラート(Cloud Monitoring)
- 詳細は [00-openquestion.md](00-openquestion.md)

## LINE チャネルシークレットの再発行(手作業)

アクセストークンは自動で発行されるため、人が行う更新作業はない。チャネルシークレットを再発行する(漏洩の疑いなど)ときだけ、次の手順を踏む。

1. LINE Developers コンソールで、対象環境のチャネルシークレットを再発行する(古い値はすぐに使えなくなる可能性がある)
2. すぐに、新しい値を Secret Manager に新しい version として追加する
3. 次の Job の実行から、`latest` の新しい値が使われる(再デプロイは不要)
4. 切り替えの間に Job が失敗しても、次の分の実行で復旧する(失敗は終了コード 1 で記録される)
