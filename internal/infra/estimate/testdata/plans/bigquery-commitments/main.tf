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

# 200 slots of the 500 committed are held by the reservations of the plan. What
# names no edition is Enterprise too.
resource "google_bigquery_capacity_commitment" "year" {
  location   = "europe-west3"
  slot_count = 300
  plan       = "ANNUAL"
  edition    = "ENTERPRISE"
}

resource "google_bigquery_capacity_commitment" "years" {
  location   = "europe-west3"
  slot_count = 100
  plan       = "THREE_YEAR"
  edition    = "ENTERPRISE"
}

resource "google_bigquery_reservation" "etl" {
  name          = "etl"
  location      = "europe-west3"
  edition       = "ENTERPRISE"
  slot_capacity = 100
}

resource "google_bigquery_capacity_commitment" "unnamed" {
  location   = "europe-west3"
  slot_count = 100
  plan       = "ANNUAL"
}

resource "google_bigquery_reservation" "unnamed" {
  name          = "unnamed"
  location      = "europe-west3"
  slot_capacity = 50
}

resource "google_bigquery_reservation" "reports" {
  name          = "reports"
  location      = "europe-west3"
  edition       = "ENTERPRISE"
  slot_capacity = 50
}

# The reservation holds more than the commitment.
resource "google_bigquery_capacity_commitment" "plus" {
  location   = "europe-west3"
  slot_count = 50
  plan       = "ANNUAL"
  edition    = "ENTERPRISE_PLUS"
}

resource "google_bigquery_reservation" "plus" {
  name          = "plus"
  location      = "europe-west3"
  edition       = "ENTERPRISE_PLUS"
  slot_capacity = 100
}

# In several regions, and of the old flat rate.
resource "google_bigquery_capacity_commitment" "several" {
  slot_count = 100
  plan       = "ANNUAL"
  edition    = "ENTERPRISE"
}

resource "google_bigquery_capacity_commitment" "flat" {
  location   = "europe-west3"
  slot_count = 100
  plan       = "MONTHLY_FLAT_RATE"
}
