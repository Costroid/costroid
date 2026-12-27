terraform {
  required_providers {
    google = { source = "hashicorp/google", version = "8.12.0" }
  }
}

# The provider names no region. No Google account: an invented token, which a
# plan with -refresh=false never sends.
provider "google" {
  project      = "costroid-example"
  access_token = "invented-token"
}

resource "google_container_cluster" "zonal" {
  name                     = "zonal"
  location                 = "europe-west3-a"
  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}

# The pool states no location. It has its cluster's.
resource "google_container_node_pool" "main" {
  name       = "main"
  cluster    = google_container_cluster.zonal.id
  node_count = 2

  node_config {
    machine_type = "e2-medium"
  }
}

# Its cluster is made elsewhere, and named by its whole id.
resource "google_container_node_pool" "elsewhere" {
  name       = "elsewhere"
  cluster    = "projects/costroid-example/locations/europe-west3-b/clusters/shop"
  node_count = 2

  node_config {
    machine_type = "e2-medium"
  }
}
