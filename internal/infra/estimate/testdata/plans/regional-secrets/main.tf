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

resource "google_secret_manager_regional_secret" "main" {
  secret_id = "main"
  location  = "europe-west3"
  topics {
    name = "projects/costroid-example/topics/rotations"
  }
  rotation {
    next_rotation_time = "2027-01-15T00:00:00Z"
    rotation_period    = "2592000s"
  }
}

resource "google_secret_manager_regional_secret_version" "first" {
  secret      = google_secret_manager_regional_secret.main.id
  secret_data = "invented"
}

# Nothing in the usage file, and no rotation.
resource "google_secret_manager_regional_secret" "quiet" {
  secret_id = "quiet"
  location  = "europe-west3"
}
