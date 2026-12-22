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

# The key ring is not in the plan, which changes no price. No use is stated.
resource "google_kms_crypto_key" "rotated" {
  name            = "rotated"
  key_ring        = "projects/costroid-example/locations/europe-west3/keyRings/shared"
  rotation_period = "7776000s"
}

# No price is stated for this algorithm.
resource "google_kms_crypto_key" "quantum" {
  name     = "quantum"
  key_ring = "projects/costroid-example/locations/europe-west3/keyRings/shared"
  purpose  = "ASYMMETRIC_SIGN"
  version_template {
    algorithm = "PQ_SIGN_ML_DSA_65"
  }
}

# Cloud HSM states none for this one, though a software key has one.
resource "google_kms_crypto_key" "edwards" {
  name     = "edwards"
  key_ring = "projects/costroid-example/locations/europe-west3/keyRings/shared"
  purpose  = "ASYMMETRIC_SIGN"
  version_template {
    algorithm        = "EC_SIGN_ED25519"
    protection_level = "HSM"
  }
}

resource "google_kms_crypto_key" "tenant" {
  name     = "tenant"
  key_ring = "projects/costroid-example/locations/europe-west3/keyRings/shared"
  version_template {
    algorithm        = "GOOGLE_SYMMETRIC_ENCRYPTION"
    protection_level = "HSM_SINGLE_TENANT"
  }
}

# Nor for a MAC key kept outside Google Cloud.
resource "google_kms_crypto_key" "partner" {
  name     = "partner"
  key_ring = "projects/costroid-example/locations/europe-west3/keyRings/shared"
  purpose  = "MAC"
  version_template {
    algorithm        = "HMAC_SHA256"
    protection_level = "EXTERNAL"
  }
}

# The algorithm is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_kms_crypto_key" "later" {
  name     = "later"
  key_ring = "projects/costroid-example/locations/europe-west3/keyRings/shared"
  purpose  = "ASYMMETRIC_SIGN"
  version_template {
    algorithm = length(google_compute_network.seed.id) > 0 ? "RSA_SIGN_PSS_2048_SHA256" : "RSA_SIGN_PSS_3072_SHA256"
  }
}

# The key is not in the plan, so its algorithm is not known.
resource "google_kms_crypto_key_version" "elsewhere" {
  crypto_key = "projects/costroid-example/locations/europe-west3/keyRings/shared/cryptoKeys/elsewhere"
}
