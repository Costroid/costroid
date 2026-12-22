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

resource "terraform_data" "known_later" {}

# No circuit of this speed is sold to a partner.
resource "google_compute_interconnect" "carrier" {
  name                 = "carrier"
  customer_name        = "Costroid Example"
  interconnect_type    = "PARTNER"
  link_type            = "LINK_TYPE_ETHERNET_400G_LR4"
  location             = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnectLocations/fra-zone1-1"
  requested_link_count = 1
}

# The partner sets the capacity, and the usage file does not state it.
resource "google_compute_interconnect_attachment" "partner" {
  name   = "partner"
  region = "europe-west3"
  router = "main"
  type = "PARTNER"
}

# The side of the partner.
resource "google_compute_interconnect_attachment" "provider" {
  name   = "provider"
  region = "europe-west3"
  router = "main"
  interconnect = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnects/main"
  bandwidth    = "BPS_1G"
  type         = "PARTNER_PROVIDER"
}

# No attachment of this capacity is sold on layer two.
resource "google_compute_interconnect_attachment" "layer-two" {
  name   = "layer-two"
  region = "europe-west3"
  router = "main"
  interconnect = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnects/main"
  bandwidth    = "BPS_20G"
  type         = "L2_DEDICATED"
}

# No partner sells this capacity.
resource "google_compute_interconnect_attachment" "too-large" {
  name   = "too-large"
  region = "europe-west3"
  router = "main"
  type = "PARTNER"
}

# The capacity is known after apply.
resource "google_compute_interconnect_attachment" "later" {
  name   = "later"
  region = "europe-west3"
  router = "main"
  interconnect = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnects/main"
  bandwidth    = terraform_data.known_later.id == "" ? "BPS_1G" : "BPS_50G"
}

# How many circuits is known after apply.
resource "google_compute_interconnect" "circuits" {
  name                 = "circuits"
  customer_name        = "Costroid Example"
  interconnect_type    = "DEDICATED"
  link_type            = "LINK_TYPE_ETHERNET_10G_LR"
  location             = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/interconnectLocations/fra-zone1-1"
  requested_link_count = length(terraform_data.known_later.id)
}
