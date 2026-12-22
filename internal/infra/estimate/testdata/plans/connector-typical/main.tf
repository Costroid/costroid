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

resource "google_vpc_access_connector" "link" {
  name          = "link"
  region        = "europe-west3"
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
}

resource "google_vpc_access_connector" "sized" {
  name          = "sized"
  region        = "europe-west3"
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
  machine_type  = "e2-standard-4"
  min_instances = 3
  max_instances = 6
}

resource "google_vpc_access_connector" "old" {
  name          = "old"
  region        = "europe-west3"
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
  machine_type  = "f1-micro"
  min_instances = 2
  max_instances = 4
}

resource "google_vpc_access_connector" "fast" {
  name           = "fast"
  region         = "europe-west3"
  network        = "default"
  ip_cidr_range  = "10.8.0.0/28"
  min_throughput = 400
  max_throughput = 800
}

resource "google_vpc_access_connector" "busy" {
  name          = "busy"
  region        = "europe-west3"
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
  min_instances = 2
  max_instances = 8
}

resource "google_monitoring_alert_policy" "errors" {
  display_name          = "errors"
  combiner              = "OR"
  notification_channels = [google_monitoring_notification_channel.mail.id]

  conditions {
    display_name = "error rate"

    condition_threshold {
      filter     = "metric.type=\"run.googleapis.com/request_count\" AND resource.type=\"cloud_run_revision\""
      comparison = "COMPARISON_GT"
      duration   = "60s"
    }
  }
}

resource "google_monitoring_notification_channel" "mail" {
  display_name = "mail"
  type         = "email"
  labels = {
    email_address = "team@example.com"
  }
}
