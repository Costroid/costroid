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

# What a value comes to is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_certificate_manager_certificate" "later" {
  name     = "later"
  location = length(google_compute_network.seed.id) > 0 ? "europe-west3" : "global"
  managed {
    domains = ["later.costroid.example"]
  }
}

# A key the plan does not describe.
resource "google_certificate_manager_certificate" "own" {
  name = "own"
  self_managed {
    pem_certificate = "invented"
    pem_private_key = "invented"
  }
}

resource "google_privateca_ca_pool" "later" {
  name     = "later"
  location = "europe-west3"
  tier     = length(google_compute_network.seed.id) > 0 ? "DEVOPS" : "ENTERPRISE"
}

resource "google_privateca_certificate_authority" "later" {
  certificate_authority_id = "later"
  location                 = "europe-west3"
  pool                     = google_privateca_ca_pool.later.name
  config {
    subject_config {
      subject {
        organization = "Costroid Example"
        common_name  = "later"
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

# In a pool that is not in the plan.
resource "google_privateca_certificate_authority" "elsewhere" {
  certificate_authority_id = "elsewhere"
  location                 = "europe-west3"
  pool                     = "shared"
  config {
    subject_config {
      subject {
        organization = "Costroid Example"
        common_name  = "elsewhere"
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
