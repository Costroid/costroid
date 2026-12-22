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

# The configuration names nothing but the place, so Google picks the machine
# and the disks.
resource "google_workbench_instance" "main" {
  name     = "main"
  location = "europe-west3-a"
}
