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

resource "google_compute_node_template" "israel" {
  name      = "israel"
  region    = "me-west1"
  node_type = "n2-node-80-640"
}

resource "google_compute_node_group" "israel" {
  name          = "israel"
  zone          = "me-west1-a"
  node_template = google_compute_node_template.israel.id
  initial_size  = 1
}

resource "google_compute_node_template" "israel_n1" {
  name      = "israel-n1"
  region    = "me-west1"
  node_type = "n1-node-96-624"
}

resource "google_compute_node_group" "israel_n1" {
  name          = "israel-n1"
  zone          = "me-west1-b"
  node_template = google_compute_node_template.israel_n1.id
  initial_size  = 1
}

# It states no size, and never has fewer than three nodes.
resource "google_compute_node_group" "scaled" {
  name          = "scaled"
  zone          = "europe-west3-a"
  node_template = google_compute_node_template.dedicated.id
  autoscaling_policy {
    mode      = "ON"
    min_nodes = 3
    max_nodes = 5
  }
}
