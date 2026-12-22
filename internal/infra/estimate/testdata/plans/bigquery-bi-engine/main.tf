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

# 2.5 GiB of memory.
resource "google_bigquery_bi_reservation" "main" {
  location = "europe-west3"
  size     = 2684354560
}

resource "google_bigquery_bi_reservation" "several" {
  location = "EU"
  size     = 1073741824
}

resource "google_bigquery_bi_reservation" "empty" {
  location = "europe-west3"
}
