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

resource "google_cloudfunctions2_function" "plain" {
  name     = "plain"
  location = "europe-west3"
}

resource "google_cloudfunctions2_function" "report" {
  name     = "report"
  location = "ME-WEST1"

  service_config {
    available_cpu      = "2"
    available_memory   = "4Gi"
    min_instance_count = 1
  }
}

resource "google_cloudfunctions2_function" "warm" {
  name     = "warm"
  location = "europe-west3"

  service_config {
    available_cpu      = "500m"
    available_memory   = "300M"
    min_instance_count = 2
  }
}

resource "google_cloudfunctions2_function" "busy" {
  name     = "busy"
  location = "europe-west3"

  service_config {
    available_cpu      = "0.083"
    min_instance_count = 1
  }
}

resource "google_cloudfunctions2_function" "unused" {
  name     = "unused"
  location = "europe-west3"

  service_config {
    available_cpu      = "1"
    available_memory   = "1G"
    min_instance_count = 0
  }
}

resource "google_cloudfunctions2_function_iam_member" "caller" {
  cloud_function = google_cloudfunctions2_function.resize.name
  location       = google_cloudfunctions2_function.resize.location
  role           = "roles/cloudfunctions.invoker"
  member         = "allUsers"
}
