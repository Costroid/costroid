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

# A zonal cluster runs its nodes in its own zone and in each zone
# node_locations adds: three zones, one node in each.
resource "google_container_cluster" "zonal" {
  name                = "zonal"
  location            = "europe-west3-a"
  node_locations      = ["europe-west3-b", "europe-west3-c"]
  initial_node_count  = 1
  deletion_protection = false
  node_config {
    machine_type = "e2-standard-2"
    disk_size_gb = 30
  }
}
