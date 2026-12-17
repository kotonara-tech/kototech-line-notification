# 03. リリース手順

`develop` の内容を prod に出し、バージョンタグとリリースノートを残す手順書。ブランチの役割、マージ方法、バージョニングの考え方は [01-operations.md](01-operations.md) が正本で、ここには、**誰が、何を、どの順で、どのコマンドで行い、何を確認するか**だけを書く。

リリースは、`develop` → `main` の PR のマージと、そのあとの `deploy-to-prod` の手動起動で行う。`main` への push では、`deploy-to-prod` は起動しない。起動では、最新の `main` の先頭の SHA を入力する。最初のジョブ `guard` が入力を検査し、通ると、QA → インフラ(Terraform)→ アプリのデプロイの順に、prod へ反映する([../engineering/02-infra.md](../engineering/02-infra.md) の「CD」)。

**Environment `prod` の承認は待たない**(D36)。起動した実行は、止めない限り、そのまま prod へ反映される。そのため、計画の確認は、起動の**前**に済ませる(`apply-to-prod` を plan のみで先に実行する)。起動したあとに止められるのは、`apply` が始まる前まで(「起動した実行を止める」)。

**検証の状態**: v1.0.1 のリリース(2026-12-09)で、正しい SHA での `guard` の成功、`apply-to-prod` の plan のみの実行(ジョブ名 `terraform (plan)`)、`deploy-to-prod` の全ジョブの成功を、実行の結果で確かめた。**未確認**なのは、`guard` が誤った SHA や ref を止めること(判定のシェルは、ローカルで確かめた)、実行のキャンセルで止める手順(特に、`plan` の途中でキャンセルしたときに、state のロックが残らないか)、「配信の確認(dev)」を手順どおりに通すこと。確かめる項目は「最初の起動で確かめること」にある。

Claude Code で進めるときは、スキル `qa-release-professional`(`.claude/skills/qa-release-professional/SKILL.md`)を使う。この手順書の順番どおりに進め、配信の確認・`main` へのマージ・`deploy-to-prod` の起動の前で、人の返事を待つ(D46)。

## 前提

| 役割 | すること | 必要なもの |
| --- | --- | --- |
| 実施者 | リリース PR の作成とマージ、`apply-to-prod`(plan のみ)と `deploy-to-prod` の手動起動、起動した実行の確認と、必要なときのキャンセル、タグとリリースの作成、確認 | リポジトリの書き込み権限。`gh`(ログイン済み)と `git`。確認には、prod の GCP プロジェクトを読み取れる `gcloud` のアカウント |
| オーナー | 失敗したあとの復旧([02-recovery.md](02-recovery.md)) | 手元のオーナー権限 |

- コマンドは、このリポジトリのクローンの中で実行する(`gh api` の `{owner}/{repo}` は、`gh` が補う)
- `<PROJECT_ID>`・`<REGION>`・`<JOB_NAME>` は、Environment `prod` の変数 `GCP_PROJECT_ID`・`REGION`・`CLOUD_RUN_JOB_NAME` の値に置き換える(`gh variable list --env prod` で読める)。`<ID>` は、`gh run list` に出る実行の ID
- `main` は Ruleset で保護され、直 push はできない([01-operations.md](01-operations.md) の「ブランチ保護(Ruleset)」)
- この手順は、フェーズ 2 の運用を前提にする([01-operations.md](01-operations.md) の「運用フェーズ」)
- 秘匿情報(Secret の値、トークン)は、この手順では使わない。読まない
- **Environment `prod` は、承認者を設定せず、承認を待たない**(D36。2026-11-01 に `gh api` で確かめた: `protection_rules` が空)。`deploy-to-prod` を起動すると、`guard` と `qa` が通れば、承認なしで `infra` と `deploy` が進む。そのため、事前確認と計画の確認は、**起動の前**に済ませる。起動のあとに止められるのは、`apply` が始まる前まで(「起動した実行を止める」)。承認を再開するときは、[../engineering/02-infra.md](../engineering/02-infra.md) の「承認を再開するとき」

## 事前確認

リリース PR を作る前に、次を確かめる。

1. `deploy-to-dev` が成功していて、「配信の確認(dev)」を人が済ませていること。どちらかが欠けているときは、リリースしない

   ```
   git fetch origin
   gh run list --workflow deploy-to-dev.yml --commit "$(git rev-parse origin/develop)"
   ```

2. リリースに含まれる変更が、意図したものと合っていること。`develop` のコミットは、スカッシュした PR 1 件ずつ

   ```
   git fetch origin
   git log --oneline origin/main..origin/develop
   git diff --stat origin/main origin/develop
   ```

3. `infra/` と `.github/` の差分を、一覧ではなく、中身まで読む(リリース PR を作ったあとは、Files changed で開いてもよい)

   ```
   git diff origin/main origin/develop -- infra/ .github/
   ```

   | 差分 | 見ること |
   | --- | --- |
   | `infra/` | 削除(`delete`)や作り直し(`replace`)につながる変更がないか。prod の `terraform plan` は PR 上では実行できないので、次の 4 で dev の plan を読む |
   | `.github/` | マージした `main` の workflow が、そのまま prod のデプロイに使われる。`infra/` と同じ重さで読む |

4. `infra/` に差分があるときは、その変更をマージしたときの `deploy-to-dev` の実行で、`terraform plan` を読む。**最新の実行は読まない**(適用済みなので、plan は「変更なし」になる)

   ```
   git log --oneline origin/main..origin/develop -- infra/
   gh run list --workflow deploy-to-dev.yml --commit <SHA> --json databaseId,conclusion,url
   gh run view <ID> --web
   ```

   - `<SHA>` は、1 行目に出たコミットの SHA。出たコミットごとに繰り返す
   - 開いた実行の画面の Summary で、`infra` ジョブの `terraform plan` を読む。削除(`delete`)や作り直し(`replace`)がないことを確かめる
   - 実行が見つからない、または失敗しているときは、リリースしない。dev に適用されていない変更を、prod へ出さない
   - dev と prod は state が違うので、同じ計画になるとは限らない。削除を含む計画は、prod では `infra` ジョブで止まる(「失敗したとき」)

5. prod の変数と、Environment の設定を読む

   ```
   gh variable list --env prod
   gh api repos/{owner}/{repo}/environments/prod --jq '.protection_rules'
   ```

   - 変数の値の前後に、空白がないこと(v1.0.0 では `GCP_PROJECT_ID` の先頭の空白で、prod のリソースが作り直された)。デプロイの最初に `.github/actions/check-vars` も検査して失敗させるが、手元で先に見る
   - `SPREADSHEET_ID` が、dev と**違う**値であること。同じだと、dev のテスト用の行が、本番の友だちに届く
   - `SLACK_CHANNEL_ID` があるときは、prod の Secret `slack-bot-token` に、有効な version があること(`gcloud secrets versions list slack-bot-token --project=<PROJECT_ID>`。値は読まない)。なければ、変数を消してからリリースし、そのあとで [02-infra.md](../engineering/02-infra.md) の「Slack の有効化」を行う。トークンがないまま起動すると、`infra` が失敗する
   - `SCHEDULER_PAUSED` が、意図した値であること。`terraform apply` が、この値(未設定は `true`)を Scheduler の一時停止の状態に設定する。リリースの手順に、Scheduler の再開は含まれない([../engineering/02-infra.md](../engineering/02-infra.md) の「Cloud Scheduler」)
   - `protection_rules` が空であること(承認を待たない設定。D36)。承認者(`required_reviewers`)が入っていると、`infra` と `deploy` が承認待ちで止まる。承認を再開したのでなければ、設定が変わっているので、オーナーに確かめる

## 配信の確認(dev)

実際に届いたか、見た目が正しいかは、機械では確かめられないため、リリースの前に、**人が画面で確かめる**。

前提: `deploy-to-dev` が成功している。dev と prod の `SPREADSHEET_ID` が違う(同じだと、ここで入れる行が、本番の友だちに届きうる)。LINE は、**dev の友だち全員に届く**。

1. dev の工程表に、次の 3 行を足す。`通知する` は `TRUE`、通知済みの列は空にする

   | 日付 | 開始時刻 | プログラム名 | 場所 | イベント名 | 配信先 |
   | --- | --- | --- | --- | --- | --- |
   | 今日 | 入力し終える時刻の 7〜10 分後 | `配信確認(両方)` | `テスト会場` | `リリース前の確認` | `["line","slack"]` |
   | 同上 | 同上 | `配信確認(LINE だけ)` | 空 | `リリース前の確認` | `["line"]` |
   | 同上 | 同上 | `配信確認(Slack だけ)` | 空 | 空 | `["slack"]` |

   - 日付を下へコピーすると、1 日ずつ進むことがある。3 行とも今日になっているかを見る
   - 開始時刻が近すぎると、次のスキャン(5 分ごと)の前に始まってしまい、届かない。`NOTIFY_LEAD_MINUTES`(既定 10 分)より先だと、届くのが遅れる
   - Slack を設定していない環境では、3 行目を省く
2. スキャンを待つ。dev の Scheduler が動いていれば(`SCHEDULER_PAUSED` が `false`)、5 分以内に動く。止まっているときは、変数を変えずに、Job を 1 回だけ手動で実行する

   ```
   gcloud run jobs execute <JOB_NAME> --project=<dev の PROJECT_ID> --region=<REGION> --wait
   ```

   そのあと、スキャンのログを読む。`通知した` が 4 件(LINE 2 件、Slack 2 件)で、`failed` が 0 であること

   ```
   gcloud logging read 'resource.type="cloud_run_job" AND jsonPayload.message:*' --project=<dev の PROJECT_ID> --freshness=30m --limit=20 --format='value(timestamp,severity,jsonPayload.message,jsonPayload.destination,jsonPayload.program,jsonPayload.notified,jsonPayload.failed,jsonPayload.error)'
   ```

3. LINE と Slack の画面を見て、次を確かめる
   - LINE に 2 件(両方・LINE だけ)、Slack に 2 件(両方・Slack だけ)届いた
   - もう 5 分待っても(Scheduler が止まっているときは、開始時刻の前に、手動でもう 1 回実行しても)、同じ通知が**もう一度届かない**
   - 文面が [catalog](../catalog/README.md) のとおりで、開始時刻が合っている。空にした場所・イベント名の行が、余分に出ていない
4. 工程表で、送った配信先の通知済みの列にだけ、日時が入っていることを見る
5. 足した 3 行を消す

### 届かないとき

| ログ | 原因と対処 |
| --- | --- |
| `スキャン完了` の `notified` が 0、`failed` も 0 | 対象の行がない。日付が今日か、開始時刻が過ぎていないか、`通知する` が `TRUE` か、通知済みの列が空かを見る |
| `工程表の行を読めないため飛ばした` | 行番号とエラーを読んで直す。`配信先` の空欄・書き間違いなど([04-timetable-sheet.md](../engineering/04-timetable-sheet.md) の「配信先の書き方」) |
| `channel_not_found` / `not_in_channel` | Slack の Bot を、送信先のチャンネルに招待する。招待済みなら、チャンネル ID とトークンが、同じアプリ・ワークスペースのものかを見る |
| `設定されていない配信先が指定されている` | その環境に `SLACK_CHANNEL_ID` がない |
| `スキャン完了` が、5 分たっても出ない | Scheduler が止まっているか、Job が失敗している(`gcloud scheduler jobs list`、`gcloud run jobs executions list`) |

失敗した配信先には、開始時刻の前なら、次のスキャンで自動的に送り直す。過ぎたら、開始時刻を 7〜10 分後に直す。

## 手順(リリース)

1. リリース PR を作る。タイトルと本文の書き方は未決(Q21)。[01-operations.md](01-operations.md) の「Issue・PR・コミットの書き方」は、1 つの Issue と関連付ける PR を前提にしていて、複数の変更を含むリリース PR には、そのまま当てはまらない

   ```
   gh api 'repos/{owner}/{repo}/milestones' --jq '.[].title'
   gh pr create --base main --head develop --title "<タイトル>" --body "<本文>" --milestone "<マイルストーン名>"
   ```

   - `<マイルストーン名>` は、**リリースするマイルストーン**(1 行目の一覧から選ぶ。命名と期間は [04-release-gate.md](04-release-gate.md))。リリースゲートは、このマイルストーンの Issue を表示する
   - 付け忘れたときは `gh pr edit <PR 番号> --milestone "<マイルストーン名>"`。付けると、ゲートが動き直す

2. `ci` の全ジョブと `release-source` が成功することを確かめ、リリースゲートのコメントを読む。必須ステータスチェックが設定されるまでは、失敗していてもマージできてしまうので、**目で確かめる**([01-operations.md](01-operations.md) の「運用フェーズ」の「現在の状態」)

   ```
   gh pr checks <PR 番号> --watch
   gh pr view <PR 番号> --json comments --jq '.comments[] | select(.body | startswith("<!-- release-gate -->")) | .body'
   ```

   - `release-source` は、PR の head が `develop` の先頭と同一かの検査。失敗したら、マージしない([01-operations.md](01-operations.md) の「リリース元の検査」の「失敗したとき」)。一覧に出ないときは、PR が競合していないかを確かめる(競合のある PR では動かない)
   - ゲートのコメントでは、マイルストーン名、済 / 対象の数、未の Issue、「対象外」の親 Issue の子の状況、末尾の「更新」の時刻を読む。ゲートは**情報の提示だけ**で、未の Issue があってもチェックは成功になる。チェックの成否ではなく、コメントの中身を読み、出してよいかを人が判断する([04-release-gate.md](04-release-gate.md))
   - Issue を閉じただけでは、コメントは更新されない。最新にするには、`gh run list --workflow release-gate.yml --limit 3` で実行の ID を調べ、`gh run rerun <ID>` で再実行する
   - コメントが出ないときは、`release-gate` の実行の Summary と警告を読む([04-release-gate.md](04-release-gate.md) の「取得やコメントに失敗したとき」)

3. レビューを受ける。事前確認の 3・4 で見た差分を伝える。他の人の Approve の必須化が設定されるまでは、Approve がなくてもマージはできる。ただし、[01-operations.md](01-operations.md) のリリースフローは、レビューを受けることにしている
4. **マージコミット**でマージする。`--delete-branch` は付けない(`develop` を消さない)

   ```
   gh pr merge <PR 番号> --merge
   ```

5. 起動で入力する SHA を取る(マージのあとに行う)

   ```
   git fetch origin
   git rev-parse origin/main
   gh pr view <PR 番号> --json mergeCommit --jq .mergeCommit.oid
   ```

   - 1 つ目が、いまの `main` の先頭の SHA(40 桁の 16 進)で、入力するのはこれ。2 つ目は、リリース PR のマージコミットの SHA
   - 2 つが一致することを、目で確かめる。一致しないときは、マージのあとに別の変更が `main` に入っている。`git log --oneline <マージコミットの SHA>..origin/main` で何が入ったかを読んでから、進む
6. `apply-to-prod` を、`apply` を false(plan のみ)にして起動し、計画を読む。`deploy-to-prod` を起動する**前**に行う

   ```
   gh workflow run apply-to-prod.yml --ref main -f sha=<5 で取った SHA> -f apply=false
   gh run list --workflow apply-to-prod.yml --event workflow_dispatch --branch main --limit 5 --json databaseId,headSha,createdAt,status
   gh run view <ID> --json jobs --jq '.jobs[].name'
   gh run watch <ID>
   gh run view <ID> --web
   ```

   - `<ID>` の選び方は、手順 8 と同じ(`headSha` が手順 5 の SHA と一致する実行のうち、`createdAt` が最も新しいもの)
   - **起動の直後に、`gh run watch` の前に**、`infra` ジョブの名前が `terraform (plan)` であることを確かめる(2 つ目の `gh run view`)。`apply` の既定は true で、承認を待たないので、`-f apply=false` を付け忘れると、そのまま prod へ `apply` される。名前が `terraform (plan / apply)` なら、`apply` が始まる前に、すぐに `gh run cancel <ID>` でキャンセルする(「起動した実行を止める」)。ジョブ名が一覧に出る時点と、そこから `apply` が始まるまでの時間は、実行では未確認
   - この実行は prod を変えない(`apply: false` のため、`apply` のステップは動かない)。`allow_destroy` は渡さない
   - 開いた実行の画面の Summary で、`infra` ジョブ(`terraform (plan)`)のステップサマリを読む
     - 「削除を含む変更」が「なし」であること。**plan のみの実行では、削除があっても失敗にならず、警告とサマリの一覧になる**(`apply` しないため)。必ず読む
     - 「terraform plan (prod)」の中身に、意図しない作成・更新がないこと。「plan に変更がないため、apply を飛ばす」が出るときは、インフラの変更がない
   - 削除を含む変更が出たとき、または意図しない変更があるときは、手順 7 に進まない。「失敗したとき」の、手順 6 の行に従う。変数の空白などの原因は、[02-recovery.md](02-recovery.md) の「防ぐ仕組み」
   - 本番の実行(手順 7)は `plan` をやり直す。手順 6 から 7 までのあいだに、GitHub の変数を変えない。別の変更が `main` に入ると、取った SHA が古くなり、手順 7 の `guard` が失敗する。そのときは、5 から取り直して、6 からやり直す
7. `deploy-to-prod` を手動で起動する。**承認は待たない**(D36)ので、`guard` と `qa` が通ると、`infra` が `plan` のあと、そのまま `apply` に進む(削除を含む計画だけは、削除のガードが止める)

   ```
   gh workflow run deploy-to-prod.yml --ref main -f sha=<5 で取った SHA>
   ```

   - `--ref main` を必ず付ける。省略すると、既定ブランチ(`develop`)で動こうとして、`guard` が失敗する
   - 最初のジョブ `guard` が、起動した ref・SHA の形式・入力が最新の `main` の先頭と一致するか・起動したコミットが同じ先頭と一致するかを確かめる。1 つでも満たさないと失敗して、以降は動かない(「失敗したとき」)
   - 手順 5 から起動までのあいだに別の変更が `main` に入ると、取った SHA が古くなり、`guard` が失敗する。そのときは、5 から取り直し、6(plan のみ)からやり直す
   - 起動したあとに止めたくなったら、すぐに「起動した実行を止める」に従う
8. 起動した `deploy-to-prod` を見る

   ```
   gh run list --workflow deploy-to-prod.yml --event workflow_dispatch --branch main --limit 5 --json databaseId,headSha,createdAt,status
   gh run watch <ID>
   ```

   - `headSha` が手順 5 の SHA と一致する実行のうち、`createdAt` が最も新しいものを選び、その `databaseId` を `<ID>` にする。起動の直後は、一覧に出ないことがある。出るまで数秒おいて、実行し直す。1 つ前の実行を選ぶと、古い結果を見て成功と思い込む
   - ジョブは、`guard` → `qa`(3 つ)→ `infra`(`terraform (plan / apply)`)→ `deploy`(`deploy`)の順に動く。承認待ちはない。前のジョブが失敗すると、後ろは動かない
   - 実行を見ているあいだに `main` が進んだときは、この実行は、入力した古い SHA のコミットのまま進む(`guard` は検査し直さない)。`apply` が始まる前なら、キャンセルし、手順 5 から取り直し、手順 6(plan のみ)からやり直す(「起動した実行を止める」)
9. 「確認」を行う
10. 「タグとリリースノート」を行う

## 起動した実行を止める

Environment `prod` は承認を待たない(D36)ので、実行を止める手段は、起動の前の確認(手順 6)と、起動したあとのキャンセルだけ。`infra` の `apply` が**始まる前**なら、キャンセルしても prod は変わらない。始まったあとは、止めない。

実行中の画面で `plan` を読んでから止めることは、当てにしない。`infra` ジョブでは、`plan` のサマリ、削除のガード、`apply` が連続して動き、人が待つステップはないため、読み終えるまでに `apply` が始まりうる(所要時間は実行では未確認)。計画の確認は、手順 6 で済ませる。キャンセルは、`main` が進んだ、`-f apply=false` を付け忘れた、誤った入力で起動した、などのときのため。

```
gh run cancel <ID>
```

| 実行の状態 | 止めるか | 理由 |
| --- | --- | --- |
| `guard`・`qa` | キャンセルしてよい | prod のリソースを変えるステップが、まだ動いていない |
| `infra` の、`apply` より前のステップ(`check-vars`・リリース元の検査・認証・`init`・`validate`・`plan`・変更の有無の判定・サマリ・削除のガード) | キャンセルしてよい | `apply` が始まっておらず、prod は変わらない。`plan` の途中でキャンセルしたとき、state のロックが残らないかは未確認(残ったときは、「失敗したとき」の、`plan` 中のキャンセルの行) |
| `infra` の `apply` が実行中 | **キャンセルしない**。終わるのを待つ | `terraform apply` を途中で止めると、一部のリソースだけが変わった状態や、state のロックが残った状態になり、state が壊れるおそれがある。`reusable-infra-deploy.yml` の `concurrency`(`cancel-in-progress: false`)は、あとから起動した実行が、実行中の `apply` を自動で取り消さないための設定で、`gh run cancel` などの手動のキャンセルは止めない |
| `infra` が成功し、`deploy` が実行中 | キャンセルできるが、インフラだけが新しい状態になる | `deploy` は Terraform を動かさないので、state は壊れない。`infra` で適用された変更は戻らず、Job のイメージは古いまま(更新の途中でないかは、「確認」の 2 で読む)。直すときは、SHA を取り直して(手順 5)、手順 6(plan のみ)からやり直し、`deploy-to-prod` を起動し直す(`infra` は、変更がなければ `apply` を飛ばす) |

`apply` が始まったかは、キャンセルの**直前**に読む。

```
gh run view <ID> --json jobs --jq '.jobs[] | select(.name | startswith("infra")) | {name, status, apply: [.steps[] | select(.name == "apply") | {status, conclusion}]}'
```

- `apply` の `status` が `in_progress` のときは、キャンセルしない。`completed` のときは、`conclusion` が `success` なら適用済み、`skipped` なら適用していない(変更がない、または plan のみ)。それ以外で、まだ始まっていないときは、キャンセルしてよい(始まる前の `status` の値は、実際の実行では未確認)
- ジョブ名が `terraform (plan)` の実行は plan のみで、`apply` のステップは飛ばされる。prod は変わらない
- 読んでからキャンセルするまでのあいだに、`apply` が始まることがある。`apply` の実行中にキャンセルが届いたときは、「失敗したとき」の対処に従う
- キャンセルしたあとは、原因を直し、SHA を取り直して(手順 5)、手順 6 からやり直す。やり直しの `plan` が state のロックで失敗したら、「失敗したとき」の、`plan` 中のキャンセルの行に従う

## 確認

`deploy-to-prod` の完了後に、次を確かめる。

1. すべてのジョブが成功していること

   ```
   gh run view <ID>
   ```

   `gh run view <ID>` で読めるのは、ジョブの成否まで。ステップサマリは出ない。サマリは、Actions の実行の画面(Summary)で読む(`gh run view <ID> --web` で開く)

   - `infra` ジョブのサマリが「削除を含む変更: なし」で、「変更 N 件」か「plan に変更がないため、apply を飛ばす」のどちらかであること
   - `deploy` ジョブのサマリに、デプロイしたか、飛ばしたかが書かれていること。`backend/` に差分がないリリースでは、飛ばされるのが正常([01-operations.md](01-operations.md) の「差分がないときの動き」)
   - ログ(`gh run view <ID> --log`)でも、「削除を含む変更: なし」と「plan に変更がないため、apply を飛ばす」は読める(スクリプトの行も一緒に出る)。「変更 N 件」は、サマリでしか読めない

2. Cloud Run Job のイメージのタグ(`:` の後ろ)を読む

   ```
   gcloud run jobs describe <JOB_NAME> --project=<PROJECT_ID> --region=<REGION> --format='value(spec.template.spec.template.spec.containers[0].image)'
   ```

   - `backend/` に差分があったリリースでは、起動で入力した SHA と一致する(手順 5 で 2 つの SHA が一致していれば、マージコミットの SHA とも同じ)
   - 差分がなかったリリースでは、前回デプロイした SHA のまま

3. Scheduler の状態と、Job の実行を読む

   ```
   gcloud scheduler jobs list --project=<PROJECT_ID> --location=<REGION>
   gcloud run jobs executions list --job=<JOB_NAME> --project=<PROJECT_ID> --region=<REGION> --limit=5
   ```

   - Scheduler の状態が、意図どおり(`ENABLED` か `PAUSED`)であること
   - `ENABLED` のときは、実行が 5 分ごとに入り、直近の実行が失敗していないこと。`PAUSED` のときは、実行は増えない

この確認は、GCP 側の状態までで、prod の LINE に通知が届くことの確認は含まない。その手順は未整備(Q24)。

## タグとリリースノート

prod へのデプロイが成功したあとに行う。タグの形式(`vMAJOR.MINOR.PATCH`)と付ける対象(`main` のマージコミット)は、[01-operations.md](01-operations.md) の「リリースとバージョニング」に従う。`X.Y.Z` を決める基準(何の変更で、どれを上げるか)は未決(Q22)。

```
gh release create vX.Y.Z --target <マージコミットの SHA> --title vX.Y.Z --generate-notes
git fetch --tags origin
```

- マージコミットの SHA は、「手順(リリース)」の 5 の `gh pr view` で読む
- タグが存在しなければ、リリースの作成と同時に、`--target` のコミットに作られる
- `--generate-notes` が、PR の一覧を生成する。変更点の補足は、`--notes` で、生成された内容の前に足せる。公開したあとの修正は `gh release edit vX.Y.Z --notes-file <ファイル>`
- 確認: `gh release view vX.Y.Z`

## 失敗したとき

| 症状 | 状態 | 対処 |
| --- | --- | --- |
| リリース PR の `ci` が失敗する | `main` は変わらない | `develop` を直す(作業ブランチ → `develop` の PR)。リリース PR の head は `develop` なので、PR に反映され、`ci` が再実行される |
| リリース PR の `release-source` が失敗する | `main` は変わらない。必須のチェックではないので、マージ自体はできてしまう | マージしない。[01-operations.md](01-operations.md) の「リリース元の検査」の「失敗したとき」に従う |
| `deploy-to-prod` の `infra` の「リリース元を検査する」が失敗する | 認証より前で止まり、prod は変わらない。`deploy` は動かない。ただし `main` は更新済み | [01-operations.md](01-operations.md) の「リリース元の検査」の「失敗したとき」に従う。検証されていないコミットを取り消すまで、次のリリースも `apply-to-prod` も実行しない |
| `deploy-to-prod` の `guard` が失敗する | `qa` 以降は動かず、prod は変わらない | 失敗のメッセージ(Actions の実行の画面のアノテーション。`gh run view <ID> --log-failed`)を読む。起動した ref が `main` でない、SHA が 40 桁の 16 進でない、SHA が最新の `main` の先頭と違う、起動したコミットが最新の `main` の先頭と違う、先頭を取得できない、のいずれか。手順 5 から SHA を取り直し、手順 6(plan のみ)からやり直す。取得できないときは、時間をおいて、同じ手順を起動し直す |
| `deploy-to-prod` の `qa` が失敗する | `infra` と `deploy` は動かず、prod は変わらない。ただし `main` は更新済み | 一時的な失敗で、`main` が進んでいないなら、`gh run rerun <ID> --failed`(下の説明)。コードの問題なら、直して再度リリースするか、急ぐなら hotfix で出す |
| `infra` が「削除を含む変更」で止まる(意図しない削除) | 削除のガードが、`apply` の前に止めた。prod は変わらない。`deploy` は動いていない | ステップサマリの一覧を読む。意図したものと確かめられるまで、`allow_destroy` を `true` にしない。変数の空白などの原因を調べる([02-recovery.md](02-recovery.md)) |
| `infra` が「削除を含む変更」で止まる(意図した削除) | 同上 | [01-operations.md](01-operations.md) の「インフラ(Terraform)の変更」の手順で適用する。適用したら、SHA を取り直して(手順 5)、手順 6(plan のみ)で変更がないことを確かめてから、`gh workflow run deploy-to-prod.yml --ref main -f sha=<最新の main の SHA>` で再度起動する(`infra` は変更なしで飛ばされ、`deploy` が動く)。そのあと、「確認」と「タグとリリースノート」を行う |
| `apply` のあとに、想定外の削除や作り直しが起きた | `apply` 済み | [02-recovery.md](02-recovery.md) の手順に従う。復旧するのはオーナー |
| 手順 6 の `plan` のみの実行で、意図しない変更・削除が見えた | `main` は更新済み。`apply: false` のため、prod は変わらない(削除があっても、plan のみの実行は失敗にならず、警告とサマリの一覧になる) | 手順 7 に進まない。原因が GitHub の変数(空白など)なら、変数を直し([02-recovery.md](02-recovery.md) の「防ぐ仕組み」)、手順 6 からやり直す。原因がコードなら、取り消す修正を hotfix(または通常のリリース)で出し、SHA を取り直して(手順 5)、手順 6 からやり直す。意図した削除なら、「`infra` が「削除を含む変更」で止まる(意図した削除)」の行の手順に従う |
| キャンセルが、`infra` の `plan` の実行中に届いた。または、やり直した `plan` が `Error acquiring the state lock` で失敗する | `apply` は始まっておらず、リソースは変わらない。state のロックが残った可能性がある(残るかは、実行では未確認。`plan` は `-lock-timeout=5m` のため、ロックが残っていると、やり直しの `plan` は 5 分待って失敗する) | 他の `plan` や `apply`(`gh run list --status in_progress`)が動いていないことを確かめてから、オーナーが手元で、エラーに出た Lock ID を使って `terraform force-unlock <Lock ID>` を実行する(`env/prod` で、[02-recovery.md](02-recovery.md) の「前提」の認証。実行での確認は未実施)。解除したら、手順 6 からやり直す |
| キャンセルが、`infra` の `apply` の実行中に届いた | `terraform apply` が途中で止まり、一部のリソースだけが変わった、または state のロックが残った可能性がある | オーナーが、手元で `terraform plan` を読み、state と実体の差を確かめる([02-recovery.md](02-recovery.md) の「前提」)。ロックが残っていれば、他の `apply` が動いていないことを確かめてから解除する(`terraform force-unlock`。実行での確認は未実施)。確かめるまで、`deploy-to-prod` も `apply-to-prod` も起動しない |
| `deploy` が失敗する | `infra` は成功済み | `gh run view <ID> --log-failed` で原因を読む。直ったら、`main` が進んでいないことを確かめて、`gh run rerun <ID> --failed`(下の説明)。進んでいるときは、手順 5 から SHA を取り直し、手順 6(plan のみ)からやり直す |

- 失敗したジョブだけの再実行(`gh run rerun <ID> --failed`)は、元の実行と同じコミット(`github.sha`)で動き、成功済みの `guard` は再実行されない。そのため、`main` が進んでいても検査されず、古い SHA のコミットが prod に出る。再実行の前に、`git fetch origin` のあと `git rev-parse origin/main` が、元の実行で入力した SHA と同じであることを確かめる。違うときは、再実行せず、手順 5 から取り直し、手順 6(plan のみ)からやり直す(新しいコミットを出した実行のあとに、古いコミットの内容を適用して、巻き戻すのを避けるため)
- 全ジョブの再実行(`gh run rerun <ID>`)は、`guard` も再実行される。入力 `sha` の引き継ぎは未確認([../engineering/02-infra.md](../engineering/02-infra.md) の「CD」)。`guard` が失敗したら、手順 5 から SHA を取り直し、手順 6(plan のみ)からやり直す
- prod を前の状態に戻す専用の手順は、決まっていない(Q23)。問題の変更を取り消す修正を、通常のリリースか、hotfix で出す
- 復旧のあとの再実行は、[02-recovery.md](02-recovery.md) の「デプロイを再実行する」に従う

## 最初の起動で確かめること

`guard` は、GitHub Actions 上の実行では確かめていない(判定のシェルだけ、ローカルで確かめた)。最初のリリースで、次を確かめる。食い違いがあれば、この手順書と [../engineering/02-infra.md](../engineering/02-infra.md) の「CD」を直す。

1. 古い SHA で、`guard` が失敗すること(prod は変わらない)。リリース PR のマージのあと、**手順 6 の plan のみの実行で計画を読み、意図どおりと確かめてから**、手順 7 の前に、マージ前の `main` の先頭を入れて起動する。`guard` が壊れていると、この起動が通って、最新の `main` が計画を読まずに prod へ反映されるため、計画を読んだあとに行う

   ```
   git fetch origin
   gh workflow run deploy-to-prod.yml --ref main -f sha=$(git rev-parse origin/main^1)
   ```

   `origin/main^1` は、マージコミットの第 1 親(マージ前の `main` の先頭)。

   - `guard` が「入力 sha ... 一致しない」で失敗し、`qa` 以降が「skipped」になること
   - 万一 `guard` が通ってしまったら、すぐに実行をキャンセルする(承認を待たないので、`qa` の成功のあとに `infra` が進む。「起動した実行を止める」。`apply` が始まる前に止める)。計画は手順 6 で読んでいるので、止めそこなっても、反映されるのは読んだ計画の内容(`main` が進んでいない場合)
   - この失敗した実行を、全ジョブで再実行(`gh run rerun <ID>`)すると、入力 `sha` が引き継がれるかが分かる。引き継がれれば、同じ「一致しない」で失敗する。引き継がれなければ、「40 桁の 16 進ではない」で失敗する(どちらも prod は変わらない)
2. `main` 以外の ref で、`guard` が失敗すること。この変更が `develop` に入ったあとなら、リリースの前に試せる

   ```
   git fetch origin
   gh workflow run deploy-to-prod.yml --ref develop -f sha=$(git rev-parse origin/develop)
   ```

   - `guard` が「起動した ref が refs/heads/main ではない」で失敗し、`qa` 以降が「skipped」になること
3. 正しい SHA の実際の起動で、`guard` が成功し、後続のジョブが動くこと。手順 6(`apply-to-prod`)では `guard` のあとに `infra` が動く(`qa` は無い)。手順 7(`deploy-to-prod`)では `guard` のあとに `qa` → `infra` → `deploy` が動く
   - 手順 6 の実行で、`-f apply=false` が効いて、`infra` ジョブが `terraform (plan)` の名前で動き、`apply` のステップが飛ばされること。サマリに「削除を含む変更」と「terraform plan (prod)」が出ること
   - `guard` のステップサマリに、「prod の起動の検査: <SHA> は、いまの main の先頭と一致した」と出ること(`github.token` で `main` の先頭を取得できている)
   - `infra` と `deploy` の `actions/checkout` が取得したコミットが、入力した SHA と同じであること(実行のログで読む)。同じでなければ、`guard` が確かめた SHA と、デプロイされるコミットが違う

## hotfix

prod の緊急修正の手順。フローの定義は [01-operations.md](01-operations.md) の「hotfix フロー(フェーズ 2)」。

1. `main` から `hotfix/*` を切る。`--no-track` で、`main` を push 先にしない

   ```
   git fetch origin
   git switch -c hotfix/<Issue 番号>-<短い説明> --no-track origin/main
   ```

2. 修正し、`make verify` を通して、コミットする
3. 作業ブランチを push し、`main` 宛ての PR を作る

   ```
   git push -u origin HEAD
   gh pr create --base main
   ```

   - マイルストーンは、閉じる Issue と同じものを付ける([01-operations.md](01-operations.md) の「Issue・PR・コミットの書き方」の「PR」)

4. `ci` と、`release-source` が(`hotfix/*` は対象外として)成功することを確かめ、レビューを受ける。Approve の必須化が設定されるまでは、Approve がなくてもマージはできる。ただし、[01-operations.md](01-operations.md) の hotfix フローは、`ci` と承認を経てマージすることにしている

   ```
   gh pr checks <PR 番号> --watch
   ```

5. マージコミットでマージする

   ```
   gh pr merge <PR 番号> --merge
   ```

6. 「手順(リリース)」の 5〜9(SHA を取る、`apply-to-prod` の plan のみの実行で計画を読む、`deploy-to-prod` の起動、実行を見る、確認)を行う。止めたいときは「起動した実行を止める」
7. 「タグとリリースノート」を行う。PATCH を上げる
8. 同じ修正を `develop` へバックマージする(`main` → `develop` の PR。スカッシュ)

   ```
   gh pr create --base develop --head main
   gh pr merge <PR 番号> --squash
   ```

   `develop` への push で `deploy-to-dev` が起動する。内容が変わらないときは、デプロイが飛ばされる([01-operations.md](01-operations.md) の「差分がないときの動き」)
