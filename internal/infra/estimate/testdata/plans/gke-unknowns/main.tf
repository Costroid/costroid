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

resource "google_container_cluster" "auto" {
  name                = "auto"
  location            = "europe-west3"
  enable_autopilot    = true
  deletion_protection = false
}

resource "google_container_cluster" "inline" {
  name                = "inline"
  location            = "europe-west3-b"
  deletion_protection = false
  node_pool {
    name       = "inline"
    node_count = 1
  }
}

resource "google_container_node_pool" "sized_later" {
  name    = "sized-later"
  cluster = google_container_cluster.inline.id
  node_config {
    machine_type = "c3-standard-8-lssd"
  }
}
