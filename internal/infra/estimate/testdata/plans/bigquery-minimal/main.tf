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
  zone         = "europe-west3-a"
  access_token = "invented-token"
}

resource "google_bigquery_dataset" "events" {
  dataset_id = "events"
  location   = "europe-west3"
}

resource "google_bigquery_reservation" "base" {
  name          = "base"
  slot_capacity = 100
  edition       = "ENTERPRISE"
  location      = "europe-west3"
}

resource "google_cloud_scheduler_job" "nightly" {
  name     = "nightly"
  schedule = "0 4 * * *"
  http_target {
    uri = "https://example.com/run"
  }
}
