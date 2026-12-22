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

resource "google_gke_backup_backup_plan" "all" {
  name     = "all"
  cluster  = "projects/costroid-example/locations/europe-west3/clusters/main"
  location = "europe-west3"

  backup_config {
    include_volume_data = true
    include_secrets     = true
    all_namespaces      = true
  }

  backup_schedule {
    cron_schedule = "0 3 * * *"
  }
}

resource "google_gke_backup_backup_plan" "shop" {
  name     = "shop"
  cluster  = "projects/costroid-example/locations/europe-west3/clusters/main"
  location = "europe-west3"

  backup_config {
    include_volume_data = true
    include_secrets     = true

    selected_namespaces {
      namespaces = ["shop", "payments"]
    }
  }

  backup_schedule {
    cron_schedule = "0 3 * * *"
  }
}

resource "google_gke_backup_restore_plan" "shop" {
  name        = "shop"
  location    = "europe-west3"
  backup_plan = google_gke_backup_backup_plan.shop.id
  cluster     = "projects/costroid-example/locations/europe-west3/clusters/main"

  restore_config {
    all_namespaces                   = true
    namespaced_resource_restore_mode = "FAIL_ON_CONFLICT"
    volume_data_restore_policy       = "RESTORE_VOLUME_DATA_FROM_BACKUP"
  }
}
