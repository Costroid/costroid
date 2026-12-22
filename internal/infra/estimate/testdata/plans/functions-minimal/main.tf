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
  zone         = "europe-west3-a"
  access_token = "invented-token"
}

resource "google_cloudfunctions2_function" "resize" {
  name     = "resize"
  location = "europe-west3"

  service_config {
    available_cpu    = "1"
    available_memory = "512Mi"
  }
}
