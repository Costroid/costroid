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

resource "google_compute_disk" "base" {
  name                   = "base"
  type                   = "hyperdisk-balanced"
  size                   = 100
  provisioned_iops       = 3000
  provisioned_throughput = 140
}

resource "google_compute_disk" "database" {
  name             = "database"
  type             = "hyperdisk-extreme"
  size             = 1000
  provisioned_iops = 40000
}

resource "google_compute_disk" "logs" {
  name                   = "logs"
  type                   = "hyperdisk-throughput"
  size                   = 4096
  provisioned_throughput = 200
}

resource "google_compute_disk" "weights" {
  name                   = "weights"
  type                   = "hyperdisk-ml"
  size                   = 500
  provisioned_throughput = 2400
  access_mode            = "READ_ONLY_MANY"
}

resource "google_compute_region_disk" "shared" {
  name                   = "shared"
  type                   = "hyperdisk-balanced-high-availability"
  size                   = 200
  region                 = "europe-west3"
  replica_zones          = ["europe-west3-a", "europe-west3-b"]
  provisioned_iops       = 5000
  provisioned_throughput = 240
}
