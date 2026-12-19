# CLAUDE.md

## プロジェクト概要

ことならテックプロジェクトのイベント情報を発信する LINE 公式 Bot のアプリケーション。

## ディレクトリ

- `docs/engineering/` 設計ドキュメント
- `docs/operations/` 運用ルール・リリース手順・復旧手順・リリースゲート
- `docs/catalog/` 配信するメッセージの正本(LINE・Slack の文面のテンプレートと例)
- `docs/mocks/` Flex Message の HTML モック(全シナリオ)
- `docs/slides/` 発表用のスライド(原稿の md と PPTX。生成は kotonara-tech/slide-template を使う)
- `backend/` バックエンド (Go, Cloud Run Job)。`make test` / `lint` / `integration-test` / `build`
- `infra/terraform/` インフラ (`bootstrap` / `env/{dev,prod}` / `modules`)
- `docs/infra/` インフラ構成図
- `scripts/verify.mjs` ドキュメントと GitHub Actions(yml)の簡単な検査(`make verify` から呼ばれる)
- `.claude/skills/` 開発用スキル: `go-professional`(backend の Go)、`infra-professional`(Terraform / GCP)、`docs-professional`(ドキュメント)、`verify-professional`(完了前の検証)、`issue-professional`(Issue を作る・直す・ボードに載せる)、`pr-professional`(PR の作成)、`qa-release-professional`(QA・配信確認・リリース)、`slack-verify` / `line-verify`(API を直接呼び、dev の Slack と自分の LINE に送って見た目を確かめる)。該当する作業の前に参照する

## 方針

- 実装前に `docs/engineering/` の設計を確認・更新する
- 通知の文面を変更したら、`docs/catalog/` と Go のテンプレートの両方を直す(一致は `make test` が確かめる)
- Flex Message を変更したら `docs/mocks/` のモックも更新する
- backend は DDD の構成。依存は `domain` ← `application` ← `infrastructure` / `interfaces` の一方向で、`domain` は標準ライブラリのみに依存する。エントリポイントは環境変数 `ROLE`(scan / 将来 api)で切り替える([docs/engineering/03-backend.md](docs/engineering/03-backend.md))
- **作業が終わったら、報告・コミット・push の前に、必ず `make verify` を実行して、失敗を 0 にする**。GitHub Actions はローカルで動かせないため、`verify-professional` の論理検証のチェックリストで確認し、push 後は `gh run` で結果を確かめる
- インフラは Terraform で管理し、GitHub Actions + OIDC でデプロイする。GAS は使わない
- Terraform の `apply` は明示的に指示されるまで実行しない
- 作業は Issue から始める。ブランチは `<種類>/<Issue番号>-<短い説明>`(例: `chore/2-title-prefix`)。Issue・PR のタイトルは `【INFRA】【BE】【DOCS】【CORE】` で始める。PR の先頭に `Closes #番号` を書いて、必ず Issue と関連付ける。**1 PR で閉じるのは 1 Issue まで**([docs/operations/01-operations.md](docs/operations/01-operations.md))
- ブランチ運用: `develop` を起点に作業し、`main` は prod の写し。`develop` と `main` は Ruleset で保護済みで、**直 push はできない**(作業ブランチを切って PR を作る。`develop` 宛てはスカッシュ、`main` 宛て(リリース)はマージコミット)。他の人の Approve の必須化は、メンバーが揃ってから([docs/operations/01-operations.md](docs/operations/01-operations.md))
- 返答・ドキュメントは日本語で書く
