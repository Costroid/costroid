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

resource "google_vpc_access_connector" "link" {
  name          = "link"
  region        = "europe-west3"
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
}
