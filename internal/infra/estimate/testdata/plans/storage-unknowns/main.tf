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

resource "google_storage_bucket" "global" {
  name     = "costroid-example-global"
  location = "EU"
}

resource "google_storage_bucket" "pair" {
  name     = "costroid-example-pair"
  location = "EUR4"
}

resource "google_storage_bucket" "unmeasured" {
  name     = "costroid-example-unmeasured"
  location = "EUROPE-WEST3"
}
