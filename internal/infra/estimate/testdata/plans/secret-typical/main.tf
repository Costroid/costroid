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

# Kept in two places, so each version is charged twice.
resource "google_secret_manager_secret" "database" {
  secret_id = "database"
  replication {
    user_managed {
      replicas { location = "europe-west3" }
      replicas { location = "me-west1" }
    }
  }
  topics {
    name = "projects/costroid-example/topics/rotate"
  }
  rotation {
    rotation_period    = "604800s"
    next_rotation_time = "2027-01-01T00:00:00Z"
  }
}

# A disabled version is charged as an enabled one.
resource "google_secret_manager_secret_version" "old" {
  secret      = google_secret_manager_secret.database.id
  secret_data = "invented"
  enabled     = false
}

resource "google_secret_manager_secret_version" "new" {
  secret      = google_secret_manager_secret.database.id
  secret_data = "invented too"
}

# Its versions are added outside Terraform.
resource "google_secret_manager_secret" "webhook" {
  secret_id = "webhook"
  replication {
    auto {}
  }
}
