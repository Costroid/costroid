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

resource "google_container_cluster" "unmeasured" {
  name                = "unmeasured"
  location            = "europe-west3"
  enable_autopilot    = true
  deletion_protection = false
}

resource "google_container_cluster" "elsewhere" {
  name                = "elsewhere"
  location            = "me-west1"
  enable_autopilot    = true
  deletion_protection = false
}
