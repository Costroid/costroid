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

resource "google_container_cluster" "live" {
  name                = "live"
  location            = "europe-west3"
  enable_autopilot    = true
  deletion_protection = false
}

resource "google_container_cluster" "staging" {
  name                = "staging"
  location            = "europe-west3"
  enable_autopilot    = true
  deletion_protection = false
}

resource "google_container_cluster" "standard" {
  name                     = "standard"
  location                 = "europe-west3-a"
  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}
