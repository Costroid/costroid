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

resource "google_kms_key_ring" "app" {
  name     = "app"
  location = "europe-west3"
}

# Four versions after three rotations.
resource "google_kms_crypto_key" "disks" {
  name            = "disks"
  key_ring        = google_kms_key_ring.app.id
  rotation_period = "7776000s"
}

resource "google_kms_crypto_key" "hardware" {
  name     = "hardware"
  key_ring = google_kms_key_ring.app.id
  version_template {
    algorithm        = "GOOGLE_SYMMETRIC_ENCRYPTION"
    protection_level = "HSM"
  }
}

resource "google_kms_crypto_key" "release" {
  name     = "release"
  key_ring = google_kms_key_ring.app.id
  purpose  = "ASYMMETRIC_SIGN"
  version_template {
    algorithm        = "EC_SIGN_P256_SHA256"
    protection_level = "HSM"
  }
}

resource "google_kms_crypto_key" "documents" {
  name     = "documents"
  key_ring = google_kms_key_ring.app.id
  purpose  = "ASYMMETRIC_SIGN"
  version_template {
    algorithm        = "RSA_SIGN_PSS_4096_SHA512"
    protection_level = "HSM"
  }
}

resource "google_kms_crypto_key" "tokens" {
  name     = "tokens"
  key_ring = google_kms_key_ring.app.id
  purpose  = "ASYMMETRIC_SIGN"
  version_template {
    algorithm = "RSA_SIGN_PKCS1_2048_SHA256"
  }
}

resource "google_kms_crypto_key" "requests" {
  name     = "requests"
  key_ring = google_kms_key_ring.app.id
  purpose  = "MAC"
  version_template {
    algorithm = "HMAC_SHA256"
  }
}

# Made without a version. The two it has are resources of their own.
resource "google_kms_crypto_key" "outside" {
  name                          = "outside"
  key_ring                      = google_kms_key_ring.app.id
  skip_initial_version_creation = true
  version_template {
    algorithm        = "EXTERNAL_SYMMETRIC_ENCRYPTION"
    protection_level = "EXTERNAL"
  }
}

resource "google_kms_crypto_key_version" "outside" {
  count      = 2
  crypto_key = google_kms_crypto_key.outside.id
  external_protection_level_options {
    external_key_uri = "https://keys.example.com/v0/keys/${count.index}"
  }
}

resource "google_kms_crypto_key_version" "second" {
  crypto_key = google_kms_crypto_key.disks.id
}

resource "google_kms_crypto_key_version" "tokens" {
  crypto_key = google_kms_crypto_key.tokens.id
}
