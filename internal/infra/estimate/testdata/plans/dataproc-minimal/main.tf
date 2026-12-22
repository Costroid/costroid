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

# One master and two workers, all of Google's choice.
resource "google_dataproc_cluster" "main" {
  name   = "main"
  region = "europe-west3"
}
