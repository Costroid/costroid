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

resource "terraform_data" "input" {
  input = { place = "europe-west3", model = "PHYSICAL", slots = 100, edition = "ENTERPRISE" }
}

resource "google_bigquery_dataset" "placeless" {
  dataset_id = "placeless"
  location   = terraform_data.input.output.place
}

resource "google_bigquery_dataset" "model_later" {
  dataset_id            = "model_later"
  location              = "europe-west3"
  storage_billing_model = terraform_data.input.output.model
}

resource "google_bigquery_dataset" "america" {
  dataset_id = "america"
}

resource "google_bigquery_dataset" "europe" {
  dataset_id = "europe"
  location   = "EU"
}

resource "google_bigquery_reservation" "unstated" {
  name          = "unstated"
  slot_capacity = 100
  location      = "europe-west3"
}

resource "google_bigquery_reservation" "slots_later" {
  name          = "slots_later"
  slot_capacity = terraform_data.input.output.slots
  edition       = "ENTERPRISE"
  location      = "europe-west3"
}

resource "google_bigquery_reservation" "edition_later" {
  name          = "edition_later"
  slot_capacity = 100
  edition       = terraform_data.input.output.edition
  location      = "europe-west3"
}

resource "google_bigquery_reservation" "placeless" {
  name          = "placeless"
  slot_capacity = 100
  edition       = "ENTERPRISE"
  location      = terraform_data.input.output.place
}

resource "google_bigquery_reservation" "america" {
  name          = "america"
  slot_capacity = 100
  edition       = "ENTERPRISE"
}

resource "google_bigquery_reservation" "paired" {
  name               = "paired"
  slot_capacity      = 100
  edition            = "ENTERPRISE_PLUS"
  location           = "europe-west3"
  secondary_location = "europe-west4"
}

resource "google_bigquery_reservation" "unmeasured" {
  name          = "unmeasured"
  slot_capacity = 0
  edition       = "STANDARD"
  location      = "europe-west3"
  autoscale {
    max_slots = 200
  }
}

resource "google_bigquery_reservation" "told" {
  name          = "told"
  slot_capacity = 0
  edition       = "ENTERPRISE"
  location      = "europe-west3"
}
