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

# The name is known after apply, which changes no price.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_dns_managed_zone" "later" {
  name     = "later"
  dns_name = "z${length(google_compute_network.seed.id)}.example.com."
}

# Queries to a record with a routing policy have a higher price.
resource "google_dns_record_set" "near" {
  name         = "near.example.com."
  managed_zone = google_dns_managed_zone.later.name
  type         = "A"
  ttl          = 300
  routing_policy {
    wrr {
      weight  = 0.8
      rrdatas = ["192.0.2.10"]
    }
    wrr {
      weight  = 0.2
      rrdatas = ["192.0.2.11"]
    }
  }
}
