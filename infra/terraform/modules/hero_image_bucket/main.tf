# 通知に載せるヒーロー画像を置く、公開のバケット。
# 置くのは、アプリが取得・検査して描き直した画像だけ(工程表に書かれた外部の URL は、利用者に直接送らない)。
# LINE と Slack が画像を取得できるよう、オブジェクトは誰でも読める。一覧(list)は公開しない。

resource "google_storage_bucket" "this" {
  project  = var.project_id
  name     = var.name
  location = var.region

  uniform_bucket_level_access = true
  # allUsers への公開を許す(このバケットは、公開が目的)
  public_access_prevention = "inherited"
  force_destroy            = false

  # 取り込んだ画像は、名前(URL のハッシュ)ごとに中身が変わらない。古いものだけを消す
  lifecycle_rule {
    condition {
      age = var.retention_days
    }
    action {
      type = "Delete"
    }
  }
}

# 誰でもオブジェクトを読める(LINE・Slack のサーバ、利用者の端末が画像を取得するため)。
# roles/storage.objectViewer には一覧の権限も含まれるため、読み取りだけの legacyObjectReader を使う
resource "google_storage_bucket_iam_member" "public_read" {
  bucket = google_storage_bucket.this.name
  role   = "roles/storage.legacyObjectReader"
  member = "allUsers"
}

# 実行用サービスアカウントは、画像を作る(objectCreator)と、取り込み済みかを確かめる(objectViewer)だけ。
# 上書き・削除はしない(同じ名前の中身は変わらないため)
resource "google_storage_bucket_iam_member" "writer" {
  for_each = toset(["roles/storage.objectCreator", "roles/storage.objectViewer"])

  bucket = google_storage_bucket.this.name
  role   = each.value
  member = "serviceAccount:${var.writer_service_account}"
}
