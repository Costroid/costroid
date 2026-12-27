terraform {
  required_providers {
    google = { source = "hashicorp/google", version = "8.12.0" }
  }
}

# No Google account: an invented token, which a plan with -refresh=false
# never sends.
provider "google" {
  project      = "costroid-example"
  region       = "us-central1"
  zone         = "us-central1-a"
  access_token = "invented-token"
}

# Google sells what runs in Iowa, South Carolina and Oregon by one SKU for the
# three, "E2 Instance Core running in Americas".
resource "google_compute_instance" "web" {
  name         = "web"
  machine_type = "e2-standard-2"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-13"
      type  = "pd-balanced"
      size  = 20
    }
  }
  network_interface {
    network = "default"
  }
}

# Google writes "(with free tier)" before the city here, and after it in
# Frankfurt.
resource "google_firestore_database" "orders" {
  name        = "orders"
  location_id = "us-central1"
  type        = "FIRESTORE_NATIVE"
}

# "Standard Storage US Regional".
resource "google_storage_bucket" "files" {
  name     = "costroid-example-files"
  location = "US-CENTRAL1"
}
