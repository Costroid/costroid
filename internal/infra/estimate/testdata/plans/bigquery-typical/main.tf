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

resource "google_bigquery_table" "clicks" {
  dataset_id          = google_bigquery_dataset.events.dataset_id
  table_id            = "clicks"
  deletion_protection = false
}

resource "google_bigquery_dataset" "compressed" {
  dataset_id            = "compressed"
  location              = "me-west1"
  storage_billing_model = "PHYSICAL"
}

resource "google_bigquery_dataset" "quiet" {
  dataset_id = "quiet"
  location   = "europe-west3"
}

resource "google_bigquery_reservation" "base" {
  name          = "base"
  slot_capacity = 100
  edition       = "ENTERPRISE"
  location      = "europe-west3"
  autoscale {
    max_slots = 300
  }
}

resource "google_bigquery_reservation" "burst" {
  name          = "burst"
  slot_capacity = 0
  edition       = "STANDARD"
  location      = "me-west1"
  autoscale {
    max_slots = 200
  }
}

resource "google_bigquery_reservation" "critical" {
  name          = "critical"
  slot_capacity = 50
  edition       = "ENTERPRISE_PLUS"
  location      = "europe-west3"
}

resource "google_cloud_scheduler_job" "nightly" {
  name     = "nightly"
  schedule = "0 4 * * *"
  http_target {
    uri = "https://example.com/run"
  }
}

resource "google_cloud_scheduler_job" "paused" {
  name     = "paused"
  schedule = "0 4 * * *"
  paused   = true
  http_target {
    uri = "https://example.com/run"
  }
}
