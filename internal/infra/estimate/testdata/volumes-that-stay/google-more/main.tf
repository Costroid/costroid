terraform {
  required_providers {
    google = { source = "hashicorp/google" }
  }
}
provider "google" {
  project      = "example"
  region       = "europe-west3"
  zone         = "europe-west3-b"
  access_token = "invented"
}
resource "google_compute_instance_template" "web" {
  name         = "web"
  machine_type = "n2-standard-2"
  disk {
    source_image = "projects/debian-cloud/global/images/debian-12-v20261201"
    auto_delete  = false
    boot         = true
    disk_type    = "pd-ssd"
    disk_size_gb = 100
  }
  network_interface { network = "default" }
}
resource "google_compute_resource_policy" "daily" {
  name   = "daily"
  region = "europe-west3"
  snapshot_schedule_policy {
    schedule {
      daily_schedule {
        days_in_cycle = 1
        start_time    = "04:00"
      }
    }
    retention_policy {
      max_retention_days = 14
    }
  }
}
