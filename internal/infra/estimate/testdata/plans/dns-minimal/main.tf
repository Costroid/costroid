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

resource "google_dns_managed_zone" "site" {
  name     = "site"
  dns_name = "example.com."
}

resource "google_dns_record_set" "www" {
  name         = "www.example.com."
  managed_zone = google_dns_managed_zone.site.name
  type         = "A"
  ttl          = 300
  rrdatas      = ["192.0.2.10"]
}
