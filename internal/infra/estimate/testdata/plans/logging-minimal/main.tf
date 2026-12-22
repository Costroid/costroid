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

resource "google_logging_project_bucket_config" "app" {
  project   = "costroid-example"
  location  = "europe-west3"
  bucket_id = "app"
}

# A day more than what is included.
resource "google_logging_project_bucket_config" "longer" {
  project        = "costroid-example"
  location       = "europe-west3"
  bucket_id      = "longer"
  retention_days = 31
}

resource "google_logging_metric" "errors" {
  name   = "errors"
  filter = "severity>=ERROR"
}

resource "google_monitoring_metric_descriptor" "carts" {
  type         = "custom.googleapis.com/shop/carts"
  display_name = "Carts"
  description  = "The carts open now"
  metric_kind  = "GAUGE"
  value_type   = "INT64"
}

resource "google_logging_project_sink" "app" {
  name        = "app"
  destination = "logging.googleapis.com/${google_logging_project_bucket_config.app.id}"
}

resource "google_monitoring_uptime_check_config" "shop" {
  display_name = "shop"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "shop.costroid.example" }
  }
  http_check {
    path = "/"
  }
}
