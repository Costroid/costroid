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

# In a multi-region.
resource "google_firestore_database" "europe" {
  name        = "europe"
  location_id = "eur3"
  type        = "FIRESTORE_NATIVE"
}

# In Datastore mode.
resource "google_firestore_database" "entities" {
  name        = "entities"
  location_id = "europe-west3"
  type        = "DATASTORE_MODE"
}

# The edition is known after apply.
resource "google_firestore_database" "edition" {
  name        = "edition"
  location_id = "europe-west3"
  type        = "FIRESTORE_NATIVE"

  database_edition = terraform_data.known_later.id == "" ? "STANDARD" : "ENTERPRISE"
}

# Whether the database can be restored to a point in time is known after apply.
resource "google_firestore_database" "recovery" {
  name        = "recovery"
  location_id = "europe-west3"
  type        = "FIRESTORE_NATIVE"

  point_in_time_recovery_enablement = terraform_data.known_later.id == "" ? "POINT_IN_TIME_RECOVERY_ENABLED" : "POINT_IN_TIME_RECOVERY_DISABLED"
}
