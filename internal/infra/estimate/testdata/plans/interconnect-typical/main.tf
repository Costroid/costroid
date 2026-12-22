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

resource "google_compute_interconnect" "office" {
  name                 = "office"
  customer_name        = "Costroid Example"
  interconnect_type    = "DEDICATED"
  link_type            = "LINK_TYPE_ETHERNET_100G_LR"
  location             = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnectLocations/fra-zone1-1"
  requested_link_count = 2
  aai_enabled          = true
}

resource "google_compute_interconnect" "other-cloud" {
  name                 = "other-cloud"
  customer_name        = "Costroid Example"
  interconnect_type    = "DEDICATED"
  link_type            = "LINK_TYPE_ETHERNET_10G_LR"
  location             = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnectLocations/fra-zone1-1"
  requested_link_count = 2
  remote_location      = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnectRemoteLocations/aws-equinix-fr5"
  requested_features   = ["IF_MACSEC"]
  aai_enabled          = true
}

resource "google_compute_interconnect" "core" {
  name                 = "core"
  customer_name        = "Costroid Example"
  interconnect_type    = "DEDICATED"
  link_type            = "LINK_TYPE_ETHERNET_400G_LR4"
  location             = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnectLocations/fra-zone1-1"
  requested_link_count = 1
}

resource "google_compute_interconnect" "carrier" {
  name                 = "carrier"
  customer_name        = "Costroid Example"
  interconnect_type    = "PARTNER"
  link_type            = "LINK_TYPE_ETHERNET_10G_LR"
  location             = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnectLocations/fra-zone1-1"
  requested_link_count = 1
}

resource "google_compute_interconnect_attachment" "small" {
  name         = "small"
  region       = "europe-west3"
  router       = "main"
  interconnect = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnects/main"
  bandwidth    = "BPS_500M"
}

resource "google_compute_interconnect_attachment" "large" {
  name         = "large"
  region       = "europe-west3"
  router       = "main"
  interconnect = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnects/main"
  bandwidth    = "BPS_20G"
  type         = "DEDICATED"
}

resource "google_compute_interconnect_attachment" "layer-two" {
  name         = "layer-two"
  region       = "europe-west3"
  router       = "main"
  interconnect = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnects/main"
  bandwidth    = "BPS_10G"
  type         = "L2_DEDICATED"
}

resource "google_compute_interconnect_attachment" "huge" {
  name         = "huge"
  region       = "europe-west3"
  router       = "main"
  interconnect = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnects/main"
  bandwidth    = "BPS_100G"
}

resource "google_compute_interconnect_attachment" "partner" {
  name                     = "partner"
  region                   = "europe-west3"
  router                   = "main"
  type                     = "PARTNER"
  edge_availability_domain = "AVAILABILITY_DOMAIN_1"
}
