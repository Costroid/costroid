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

resource "google_spanner_instance" "orders" {
  config           = "regional-europe-west3"
  display_name     = "Orders"
  edition          = "STANDARD"
  processing_units = 100
}

resource "google_spanner_database" "orders" {
  instance = google_spanner_instance.orders.name
  name     = "orders"
}
