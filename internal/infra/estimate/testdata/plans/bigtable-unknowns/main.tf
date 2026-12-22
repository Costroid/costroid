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

# The provider gives a cluster with no zone its own.
resource "google_bigtable_instance" "zone" {
  name = "zone-instance"

  cluster {
    cluster_id = "zone-a"
    num_nodes  = 1
  }
}

resource "google_bigtable_instance" "nodes" {
  name = "nodes-instance"

  cluster {
    cluster_id = "nodes-a"
    zone       = "europe-west3-a"
    num_nodes  = length(google_compute_network.seed.id) > 0 ? 2 : 1
  }
}

resource "google_bigtable_instance" "scaled" {
  name = "scaled-instance"

  cluster {
    cluster_id = "scaled-a"
    zone       = "europe-west3-a"

    autoscaling_config {
      min_nodes  = length(google_compute_network.seed.id) > 0 ? 2 : 1
      max_nodes  = 5
      cpu_target = 50
    }
  }
}

resource "google_bigtable_instance" "edition" {
  name    = "edition-instance"
  edition = length(google_compute_network.seed.id) > 0 ? "ENTERPRISE" : "ENTERPRISE_PLUS"

  cluster {
    cluster_id = "edition-a"
    zone       = "europe-west3-a"
    num_nodes  = 1
  }
}

resource "google_bigtable_instance" "storage" {
  name = "storage-instance"

  cluster {
    cluster_id   = "storage-a"
    zone         = "europe-west3-a"
    num_nodes    = 1
    storage_type = length(google_compute_network.seed.id) > 0 ? "SSD" : "HDD"
  }
}
