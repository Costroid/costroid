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

# No version is named, which makes an environment of Gen 3, and no usage is
# stated.
resource "google_composer_environment" "main" {
  name   = "main"
  region = "europe-west3"
}
