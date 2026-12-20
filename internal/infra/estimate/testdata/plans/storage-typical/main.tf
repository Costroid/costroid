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

resource "google_storage_bucket" "logs" {
  name          = "costroid-example-logs"
  location      = "europe-west3"
  storage_class = "NEARLINE"
}

resource "google_storage_bucket" "backups" {
  name          = "costroid-example-backups"
  location      = "EUROPE-WEST3"
  storage_class = "COLDLINE"
}

resource "google_storage_bucket" "vault" {
  name          = "costroid-example-vault"
  location      = "EUROPE-WEST3"
  storage_class = "ARCHIVE"
}

resource "google_storage_bucket" "media" {
  name     = "costroid-example-media"
  location = "EUROPE-WEST3"
  autoclass {
    enabled = true
  }
}
