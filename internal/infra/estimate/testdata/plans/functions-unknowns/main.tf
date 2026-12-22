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

resource "terraform_data" "input" {
  input = { place = "europe-west3", tier = "STANDARD_HA", mode = "READ_REPLICAS_ENABLED", size = 5, machine = "e2-micro", count = 3, cpu = "1", memory = "1Gi" }
}

resource "google_cloudfunctions2_function" "placeless" {
  name     = "placeless"
  location = terraform_data.input.output.place

  service_config {
    available_cpu = "1"
  }
}

resource "google_cloudfunctions2_function" "cpu_later" {
  name     = "cpu-later"
  location = "europe-west3"

  service_config {
    available_cpu      = terraform_data.input.output.cpu
    available_memory   = "1Gi"
    min_instance_count = 1
  }
}

resource "google_cloudfunctions2_function" "memory_later" {
  name     = "memory-later"
  location = "europe-west3"

  service_config {
    available_cpu    = "1"
    available_memory = terraform_data.input.output.memory
  }
}

resource "google_cloudfunctions2_function" "kept_later" {
  name     = "kept-later"
  location = "europe-west3"

  service_config {
    available_cpu      = "1"
    available_memory   = "1Gi"
    min_instance_count = terraform_data.input.output.count
  }
}

resource "google_cloudfunctions2_function" "unused" {
  name     = "unused"
  location = "europe-west3"
}

resource "google_cloudfunctions2_function" "elsewhere" {
  name     = "elsewhere"
  location = "europe-west4"

  service_config {
    available_cpu = "1"
  }
}
