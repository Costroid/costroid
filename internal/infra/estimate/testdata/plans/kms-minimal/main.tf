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

# A software key for encryption, with the one version made with it.
resource "google_kms_crypto_key" "data" {
  name     = "data"
  key_ring = google_kms_key_ring.app.id
}

resource "google_kms_crypto_key_iam_member" "app" {
  crypto_key_id = google_kms_crypto_key.data.id
  role          = "roles/cloudkms.cryptoKeyEncrypterDecrypter"
  member        = "allAuthenticatedUsers"
}
