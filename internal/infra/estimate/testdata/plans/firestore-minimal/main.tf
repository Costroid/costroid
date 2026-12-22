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

# No usage is stated.
resource "google_firestore_database" "main" {
  name        = "(default)"
  location_id = "europe-west3"
  type        = "FIRESTORE_NATIVE"
}
