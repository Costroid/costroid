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

resource "google_compute_disk" "data" {
  name                   = "data"
  type                   = "hyperdisk-balanced"
  size                   = 500
  provisioned_iops       = 6000
  provisioned_throughput = 290
}
