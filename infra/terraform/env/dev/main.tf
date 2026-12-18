locals {
  env = "dev"

  # チャンネル ID があるときだけ、Slack の設定とトークンを Job に渡す
  slack_enabled = var.slack_channel_id != ""

  # ヒーロー画像のバケット。プロジェクト ID を含めて、全世界で一意にする
  hero_image_bucket = "${var.project_id}-hero-images"

  # 既定の画像とリンクは、空ならアプリの既定値を使う(Job に渡さない)
  link_env = { for k, v in {
    FALLBACK_HERO_IMAGE_URL = var.fallback_hero_image_url
    DETAIL_URL              = var.detail_url
  } : k => v if v != "" }
}

module "apis" {
  source = "../../modules/apis"

  project_id = var.project_id
}

module "github_oidc" {
  source = "../../modules/github_oidc"

  project_id        = var.project_id
  github_repository = var.github_repository
  allowed_ref       = ""

  depends_on = [module.apis]
}

module "artifact_registry" {
  source = "../../modules/artifact_registry"

  project_id  = var.project_id
  region      = var.region
  name        = "line-notifier"
  description = "line-notifier のコンテナイメージ"

  depends_on = [module.apis]
}

module "secret_manager" {
  source = "../../modules/secret_manager"

  project_id = var.project_id
  # slack-bot-token は、Slack を使う環境(slack_channel_id を設定)だけが参照する。入れ物は常に作り、
  # 本物の値を登録してから slack_channel_id を設定するので、仮の version は要らない(02-infra.md の「Slack の有効化」)
  secret_ids = ["line-channel-secret", "slack-bot-token"]

  # 仮の version は初回の apply のためだけに要る。dev は本物の値を登録済みなので、1 つも作らない。
  # 新しい Secret を足すときは、その Secret の ID だけを入れる(02-infra.md の初回セットアップ 5)
  placeholder_secret_ids = []

  depends_on = [module.apis]
}

module "cloud_run_job_scan" {
  source = "../../modules/cloud_run_job"

  project_id          = var.project_id
  region              = var.region
  name                = "line-notifier-scan"
  deletion_protection = false

  # CI のインテグレーションテストが、実行用サービスアカウントとして工程表を読むため(dev のみ)
  token_creator_members = ["serviceAccount:${module.github_oidc.deployer_service_account}"]

  # 同一バイナリを環境変数で切り替える。ROLE がこのプロセスの役割を決める
  env_vars = merge({
    APP_ENV             = local.env
    ROLE                = "scan"
    SPREADSHEET_ID      = var.spreadsheet_id
    LINE_CHANNEL_ID     = var.line_channel_id
    NOTIFY_LEAD_MINUTES = tostring(var.notify_lead_minutes)
    HERO_IMAGE_BUCKET   = local.hero_image_bucket
  }, local.link_env, local.slack_enabled ? { SLACK_CHANNEL_ID = var.slack_channel_id } : {})

  # アクセストークンは保管しない。アプリが LINE_CHANNEL_ID と LINE_CHANNEL_SECRET から、
  # 実行のたびにステートレスなチャネルアクセストークンを発行する
  secret_env_vars = merge({
    LINE_CHANNEL_SECRET = module.secret_manager.secret_ids["line-channel-secret"]
  }, local.slack_enabled ? { SLACK_BOT_TOKEN = module.secret_manager.secret_ids["slack-bot-token"] } : {})

  depends_on = [module.apis]
}

module "hero_image_bucket" {
  source = "../../modules/hero_image_bucket"

  project_id             = var.project_id
  region                 = var.region
  name                   = local.hero_image_bucket
  writer_service_account = module.cloud_run_job_scan.runtime_service_account

  # バケットの作成には、デプロイ用サービスアカウントが自身に付与する roles/storage.admin が要る。
  # module.github_oidc の付与と反映待ちが終わってから作る(#54)
  depends_on = [module.apis, module.github_oidc]
}

module "cloud_scheduler_scan" {
  source = "../../modules/cloud_scheduler"

  project_id   = var.project_id
  region       = var.region
  name         = "line-notifier-scan"
  description  = "工程表をスキャンして開始間近のプログラムを通知する"
  job_name     = module.cloud_run_job_scan.name
  job_location = module.cloud_run_job_scan.location
  paused       = var.scheduler_paused

  depends_on = [module.apis]
}
