variable "project_id" {
  type = string
}

variable "region" {
  type = string
}

variable "name" {
  description = "バケット名(全世界で一意)"
  type        = string
}

variable "writer_service_account" {
  description = "画像を取り込む、実行用サービスアカウントのメールアドレス"
  type        = string
}

variable "retention_days" {
  description = "取り込んだ画像を残す日数。過ぎたものは消え、次に使われたときに取り込み直す"
  type        = number
  default     = 365
}
