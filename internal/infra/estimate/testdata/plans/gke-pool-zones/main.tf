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

# A pool that names no zones of its own runs in its cluster's: two zones
# of the regional cluster, and the zonal cluster's own zone and the one it
# adds.
resource "google_container_cluster" "regional" {
  name                     = "regional"
  location                 = "europe-west3"
  node_locations           = ["europe-west3-a", "europe-west3-b"]
  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}

resource "google_container_node_pool" "regional" {
  name       = "regional"
  cluster    = google_container_cluster.regional.id
  location   = "europe-west3"
  node_count = 1
  node_config {
    machine_type = "e2-standard-2"
    disk_size_gb = 30
  }
}

resource "google_container_cluster" "zonal" {
  name                     = "zonal"
  location                 = "europe-west3-a"
  node_locations           = ["europe-west3-c"]
  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}

resource "google_container_node_pool" "zonal" {
  name       = "zonal"
  cluster    = google_container_cluster.zonal.id
  node_count = 2
  node_config {
    machine_type = "e2-standard-2"
    disk_size_gb = 30
  }
}
