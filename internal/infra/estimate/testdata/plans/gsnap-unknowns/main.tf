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

resource "terraform_data" "known_later" {}

# Google picks where the snapshots are kept.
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

# Kept in a multi-region.
resource "google_compute_resource_policy" "europe" {
  name   = "europe"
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

    snapshot_properties {
      storage_locations = ["eu"]
    }
  }
}

resource "google_compute_snapshot" "nearest" {
  name        = "nearest"
  source_disk = "projects/costroid-example/zones/europe-west3-a/disks/data"
}

resource "google_compute_snapshot" "europe" {
  name              = "europe"
  source_disk       = "projects/costroid-example/zones/europe-west3-a/disks/data"
  storage_locations = ["eu"]
}

resource "google_compute_image" "nearest" {
  name        = "nearest"
  source_disk = "projects/costroid-example/zones/europe-west3-a/disks/data"
}

resource "google_compute_image" "europe" {
  name              = "europe"
  source_disk       = "projects/costroid-example/zones/europe-west3-a/disks/data"
  storage_locations = ["eu"]
}

# The region is known after apply.
resource "google_compute_snapshot" "later" {
  name              = "later"
  source_disk       = "projects/costroid-example/zones/europe-west3-a/disks/data"
  storage_locations = [terraform_data.known_later.id]
}
