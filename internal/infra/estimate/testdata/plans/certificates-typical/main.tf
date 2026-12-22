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

# The first 100 global certificates of the project are free.
resource "google_certificate_manager_certificate" "tenant" {
  count = 101
  name  = format("tenant-%03d", count.index)
  managed {
    domains = ["t${count.index}.costroid.example"]
  }
}

# The certificates of a region have 100 free ones of their own.
resource "google_certificate_manager_certificate" "regional" {
  count    = 101
  name     = format("regional-%03d", count.index)
  location = "europe-west3"
  managed {
    domains = ["r${count.index}.costroid.example"]
  }
}

# Another project has its own free ones.
resource "google_certificate_manager_certificate" "other" {
  project = "costroid-example-2"
  name    = "other"
  self_managed {
    pem_certificate = "invented"
    pem_private_key = "invented"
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

# Issues certificates at each of the three prices.
resource "google_privateca_ca_pool" "devices" {
  name     = "devices"
  location = "europe-west3"
  tier     = "DEVOPS"
}

resource "google_privateca_ca_pool" "internal" {
  name     = "internal"
  location = "europe-west3"
  tier     = "ENTERPRISE"
}

resource "google_privateca_certificate_authority" "devices" {
  certificate_authority_id = "devices"
  location                 = "europe-west3"
  pool                     = google_privateca_ca_pool.devices.name
  config {
    subject_config {
      subject {
        organization = "Costroid Example"
        common_name  = "devices"
      }
    }
    x509_config {
      ca_options {
        is_ca = true
      }
      key_usage {
        base_key_usage {
          cert_sign = true
        }
        extended_key_usage {}
      }
    }
  }
  key_spec {
    algorithm = "EC_P256_SHA256"
  }
}

resource "google_privateca_certificate_authority" "internal" {
  certificate_authority_id = "internal"
  location                 = "europe-west3"
  pool                     = google_privateca_ca_pool.internal.name
  config {
    subject_config {
      subject {
        organization = "Costroid Example"
        common_name  = "internal"
      }
    }
    x509_config {
      ca_options {
        is_ca = true
      }
      key_usage {
        base_key_usage {
          cert_sign = true
        }
        extended_key_usage {}
      }
    }
  }
  key_spec {
    algorithm = "EC_P256_SHA256"
  }
}

resource "google_privateca_certificate_template" "server" {
  name     = "server"
  location = "europe-west3"
}

resource "google_certificate_manager_certificate_map" "shop" {
  name = "shop"
}
