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
resource "google_compute_firewall_policy" "organization" {
  parent     = "organizations/123456789012"
  short_name = "organization"
}
