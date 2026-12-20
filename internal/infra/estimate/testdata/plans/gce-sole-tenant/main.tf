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

resource "google_compute_node_template" "dedicated" {
  name      = "dedicated"
  region    = "europe-west3"
  node_type = "n2-node-80-640"
}

resource "google_compute_node_group" "dedicated" {
  name          = "dedicated"
  zone          = "europe-west3-a"
  node_template = google_compute_node_template.dedicated.id
  initial_size  = 2
}

resource "google_compute_instance" "tenant" {
  name         = "tenant"
  machine_type = "n2-standard-16"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 50
      type  = "pd-balanced"
    }
  }
  scheduling {
    node_affinities {
      key      = "compute.googleapis.com/node-group-name"
      operator = "IN"
      values   = [google_compute_node_group.dedicated.name]
    }
  }
  network_interface {
    network = "default"
  }
}
