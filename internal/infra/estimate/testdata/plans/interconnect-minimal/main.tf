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

resource "google_compute_interconnect" "main" {
  name                 = "main"
  customer_name        = "Costroid Example"
  interconnect_type    = "DEDICATED"
  link_type            = "LINK_TYPE_ETHERNET_10G_LR"
  location             = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnectLocations/fra-zone1-1"
  requested_link_count = 1
}

resource "google_compute_interconnect_attachment" "main" {
  name         = "main"
  region       = "europe-west3"
  router       = "main"
  interconnect = google_compute_interconnect.main.id
}
