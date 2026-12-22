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

resource "google_certificate_manager_certificate" "shop" {
  name = "shop"
  managed {
    domains = ["shop.costroid.example"]
  }
}

resource "google_certificate_manager_trust_config" "clients" {
  name     = "clients"
  location = "global"
  trust_stores {
    trust_anchors {
      pem_certificate = "invented"
    }
  }
}

resource "google_privateca_ca_pool" "internal" {
  name     = "internal"
  location = "europe-west3"
  tier     = "ENTERPRISE"
}

resource "google_privateca_certificate_authority" "root" {
  certificate_authority_id = "root"
  location                 = "europe-west3"
  pool                     = google_privateca_ca_pool.internal.name
  config {
    subject_config {
      subject {
        organization = "Costroid Example"
        common_name  = "root"
      }
    }
    x509_config {
      ca_options {
        is_ca = true
      }
      key_usage {
        base_key_usage {
          cert_sign = true
          crl_sign  = true
        }
        extended_key_usage {}
      }
    }
  }
  key_spec {
    algorithm = "EC_P256_SHA256"
  }
}
