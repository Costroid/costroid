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

resource "google_compute_disk" "data" {
  name = "data"
  zone = "europe-west3-a"
  type = "pd-balanced"
  size = 200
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

    snapshot_properties {
      storage_locations = ["europe-west3"]
    }
  }
}

resource "google_compute_disk_resource_policy_attachment" "daily" {
  name = google_compute_resource_policy.daily.name
  disk = google_compute_disk.data.name
  zone = "europe-west3-a"
}

resource "google_compute_resource_policy" "office_hours" {
  name   = "office-hours"
  region = "europe-west3"

  instance_schedule_policy {
    time_zone = "Europe/Berlin"

    vm_start_schedule {
      schedule = "0 7 * * 1-5"
    }

    vm_stop_schedule {
      schedule = "0 19 * * 1-5"
    }
  }
}

resource "google_compute_snapshot" "release" {
  name              = "before-release"
  source_disk       = google_compute_disk.data.id
  zone              = "europe-west3-a"
  storage_locations = ["europe-west3"]
}

resource "google_compute_snapshot" "yearly" {
  name              = "yearly"
  source_disk       = google_compute_disk.data.id
  zone              = "europe-west3-a"
  snapshot_type     = "ARCHIVE"
  storage_locations = ["europe-west3"]
}

resource "google_compute_image" "base" {
  name              = "base"
  source_disk       = google_compute_disk.data.id
  storage_locations = ["europe-west3"]
}

# No usage is stated.
resource "google_compute_snapshot" "spare" {
  name              = "spare"
  source_disk       = google_compute_disk.data.id
  zone              = "europe-west3-a"
  storage_locations = ["europe-west3"]
}

# No usage is stated.
resource "google_compute_image" "spare" {
  name              = "spare"
  source_disk       = google_compute_disk.data.id
  storage_locations = ["europe-west3"]
}
