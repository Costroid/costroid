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

resource "google_firestore_database" "main" {
  name        = "(default)"
  location_id = "europe-west3"
  type        = "FIRESTORE_NATIVE"

  database_edition                  = "STANDARD"
  point_in_time_recovery_enablement = "POINT_IN_TIME_RECOVERY_ENABLED"
}

resource "google_firestore_database" "orders" {
  name        = "orders"
  location_id = "europe-west3"
  type        = "FIRESTORE_NATIVE"

  database_edition = "ENTERPRISE"
}

resource "google_firestore_database" "ledger" {
  name        = "ledger"
  location_id = "europe-west3"
  type        = "FIRESTORE_NATIVE"

  database_edition                  = "ENTERPRISE"
  point_in_time_recovery_enablement = "POINT_IN_TIME_RECOVERY_ENABLED"
}

resource "google_firestore_index" "customers" {
  database   = google_firestore_database.main.name
  collection = "customers"

  fields {
    field_path = "country"
    order      = "ASCENDING"
  }

  fields {
    field_path = "joined"
    order      = "DESCENDING"
  }
}

resource "google_firestore_backup_schedule" "daily" {
  database  = google_firestore_database.main.name
  retention = "604800s"

  daily_recurrence {}
}

resource "google_firestore_document" "settings" {
  database    = google_firestore_database.main.name
  collection  = "settings"
  document_id = "site"
  fields      = jsonencode({ open = { booleanValue = true } })
}
