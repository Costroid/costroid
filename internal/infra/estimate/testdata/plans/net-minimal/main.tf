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

resource "google_compute_address" "lb" {
  name = "lb"
}

resource "google_compute_forwarding_rule" "web" {
  name       = "web"
  target     = "projects/costroid-example/regions/europe-west3/targetPools/web"
  port_range = "80"
  ip_address = google_compute_address.lb.address
}

resource "google_compute_address" "spare" {
  name = "spare"
}
