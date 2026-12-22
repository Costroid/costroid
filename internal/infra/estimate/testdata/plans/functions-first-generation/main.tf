terraform {
  required_providers {
    google = { source = "hashicorp/google", version = "8.12.0" }
  }
}

# No Google account: an invented token, which a plan with -refresh=false
# never sends.
provider "google" {
  project      = "costroid-example"
  region       = "europe-west3"
  access_token = "invented-token"
}

# Its output is known only after the apply.
resource "terraform_data" "later" {
  input = "later"
}

resource "google_cloudfunctions_function" "plain" {
  name                  = "plain"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "plain.zip"
  trigger_http          = true
  entry_point           = "main"

}

resource "google_cloudfunctions_function" "unstated" {
  name                  = "unstated"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "unstated.zip"
  trigger_http          = true
  entry_point           = "main"

}

resource "google_cloudfunctions_function" "kept" {
  name                  = "kept"
  region                = "southamerica-east1"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "kept.zip"
  trigger_http          = true
  entry_point           = "main"
  available_memory_mb   = 2048
  min_instances         = 2
}

resource "google_cloudfunctions_function" "kept_busy" {
  name                  = "kept-busy"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "kept_busy.zip"
  trigger_http          = true
  entry_point           = "main"
  available_memory_mb   = 512
  min_instances         = 1
}

resource "google_cloudfunctions_function" "kept_idle" {
  name                  = "kept-idle"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "kept_idle.zip"
  trigger_http          = true
  entry_point           = "main"
  available_memory_mb   = 1024
  min_instances         = 1
}

resource "google_cloudfunctions_function" "mb_128" {
  name                  = "mb-128"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "mb_128.zip"
  trigger_http          = true
  entry_point           = "main"
  available_memory_mb   = 128
}

resource "google_cloudfunctions_function" "mb_1024" {
  name                  = "mb-1024"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "mb_1024.zip"
  trigger_http          = true
  entry_point           = "main"
  available_memory_mb   = 1024
}

resource "google_cloudfunctions_function" "mb_4096" {
  name                  = "mb-4096"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "mb_4096.zip"
  trigger_http          = true
  entry_point           = "main"
  available_memory_mb   = 4096
}

resource "google_cloudfunctions_function" "mb_8192" {
  name                  = "mb-8192"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "mb_8192.zip"
  trigger_http          = true
  entry_point           = "main"
  available_memory_mb   = 8192
}

resource "google_cloudfunctions_function" "large" {
  name                  = "large"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "large.zip"
  trigger_http          = true
  entry_point           = "main"
  available_memory_mb   = 16384
}

resource "google_cloudfunctions_function" "later_memory" {
  name                  = "later-memory"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "later_memory.zip"
  trigger_http          = true
  entry_point           = "main"
  available_memory_mb   = terraform_data.later.output
}

resource "google_cloudfunctions_function" "later_least" {
  name                  = "later-least"
  region                = "europe-west3"
  runtime               = "nodejs22"
  source_archive_bucket = "costroid-example-code"
  source_archive_object = "later_least.zip"
  trigger_http          = true
  entry_point           = "main"
  min_instances         = terraform_data.later.output
}

resource "google_compute_project_cloud_armor_tier" "standard" {
  project          = "costroid-example"
  cloud_armor_tier = "CA_STANDARD"
}

resource "google_compute_project_cloud_armor_tier" "paygo" {
  project          = "costroid-shop"
  cloud_armor_tier = "CA_ENTERPRISE_PAYGO"
}

resource "google_compute_project_cloud_armor_tier" "annual" {
  project          = "costroid-data"
  cloud_armor_tier = "CA_ENTERPRISE_ANNUAL"
}

resource "google_compute_project_cloud_armor_tier" "later" {
  project          = "costroid-later"
  cloud_armor_tier = terraform_data.later.output
}
