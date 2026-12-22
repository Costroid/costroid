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

resource "google_artifact_registry_repository" "images" {
  repository_id = "images"
  location      = "europe-west3"
  format        = "DOCKER"
  vulnerability_scanning_config {
    enablement_config = "DISABLED"
  }
}

# A remote repository keeps what it fetched.
resource "google_artifact_registry_repository" "npm" {
  repository_id = "npm"
  location      = "europe"
  format        = "NPM"
  mode          = "REMOTE_REPOSITORY"
  remote_repository_config {
    npm_repository {
      public_repository = "NPMJS"
    }
  }
}

# A virtual one stores nothing.
resource "google_artifact_registry_repository" "all" {
  repository_id = "all"
  location      = "europe-west3"
  format        = "NPM"
  mode          = "VIRTUAL_REPOSITORY"
  virtual_repository_config {
    upstream_policies {
      id         = "npm"
      repository = google_artifact_registry_repository.npm.id
      priority   = 10
    }
  }
}
