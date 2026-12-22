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

# No use is stated, and the format is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_artifact_registry_repository" "later" {
  repository_id = "later"
  location      = "me-west1"
  format        = length(google_compute_network.seed.id) > 0 ? "DOCKER" : "NPM"
}
