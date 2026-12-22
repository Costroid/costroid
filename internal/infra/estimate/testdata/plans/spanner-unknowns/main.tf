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

# What a value comes to is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_spanner_instance" "edition" {
  config       = "regional-europe-west3"
  display_name = "Edition"
  edition      = length(google_compute_network.seed.id) > 0 ? "ENTERPRISE" : "STANDARD"
  num_nodes    = 1
}

resource "google_spanner_instance" "nodes" {
  config       = "regional-europe-west3"
  display_name = "Nodes"
  edition      = "STANDARD"
  num_nodes    = length(google_compute_network.seed.id) > 0 ? 2 : 1
}

resource "google_spanner_instance" "units" {
  config           = "regional-europe-west3"
  display_name     = "Units"
  edition          = "STANDARD"
  processing_units = length(google_compute_network.seed.id) > 0 ? 200 : 100
}

resource "google_spanner_instance" "limits" {
  config       = "regional-europe-west3"
  display_name = "Limits"
  edition      = "ENTERPRISE"

  autoscaling_config {
    autoscaling_limits {
      min_processing_units = length(google_compute_network.seed.id) > 0 ? 2000 : 1000
      max_processing_units = 5000
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

resource "google_spanner_instance" "place" {
  config       = length(google_compute_network.seed.id) > 0 ? "regional-europe-west3" : "regional-me-west1"
  display_name = "Place"
  edition      = "STANDARD"
  num_nodes    = 1
}

resource "google_spanner_instance" "kind" {
  config        = "regional-europe-west3"
  display_name  = "Kind"
  num_nodes     = 1
  instance_type = length(google_compute_network.seed.id) > 0 ? "PROVISIONED" : "FREE_INSTANCE"
}
