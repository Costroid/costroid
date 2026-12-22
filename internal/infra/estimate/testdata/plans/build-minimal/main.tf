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

resource "google_cloudbuild_trigger" "shop" {
  name     = "shop"
  filename = "cloudbuild.yaml"
  github {
    owner = "costroid-example"
    name  = "shop"
    push {
      branch = "^main$"
    }
  }
}

resource "google_cloudbuild_worker_pool" "private" {
  name     = "private"
  location = "europe-west3"
  worker_config {
    machine_type = "e2-standard-4"
    disk_size_gb = 100
  }
}

resource "google_clouddeploy_delivery_pipeline" "shop" {
  name     = "shop"
  location = "europe-west3"
  serial_pipeline {
    stages {
      target_id = "staging"
    }
    stages {
      target_id = "production"
    }
  }
}
