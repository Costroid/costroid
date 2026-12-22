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

# More than a billion queries a month, which have a second price.
resource "google_dns_managed_zone" "public" {
  name     = "public"
  dns_name = "example.com."
}

resource "google_dns_managed_zone" "private" {
  name       = "private"
  dns_name   = "internal.example.com."
  visibility = "private"
  private_visibility_config {
    networks {
      network_url = "projects/costroid-example/global/networks/app"
    }
  }
}
