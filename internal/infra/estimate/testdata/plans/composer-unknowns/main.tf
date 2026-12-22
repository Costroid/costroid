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

resource "terraform_data" "known_later" {}

# The version is known after apply.
resource "google_composer_environment" "version" {
  name   = "version"
  region = "europe-west3"

  config {
    software_config {
      image_version = "composer-${length(terraform_data.known_later.id)}-airflow-2"
    }
  }
}

# Legacy Gen 1.
resource "google_composer_environment" "legacy" {
  name   = "legacy"
  region = "europe-west3"

  config {
    software_config {
      image_version = "composer-1-airflow-2"
    }
  }
}

# Gen 2, with neither a size nor what its components are given.
resource "google_composer_environment" "bare" {
  name   = "bare"
  region = "europe-west3"

  config {
    software_config {
      image_version = "composer-2-airflow-2"
    }
  }
}

# Gen 2, of a size known after apply, with workers alone.
resource "google_composer_environment" "partial" {
  name   = "partial"
  region = "europe-west3"

  config {
    software_config {
      image_version = "composer-2-airflow-2"
    }

    environment_size = terraform_data.known_later.id == "" ? "ENVIRONMENT_SIZE_SMALL" : "ENVIRONMENT_SIZE_LARGE"

    workloads_config {
      worker {
        cpu       = 1
        min_count = 3
        max_count = 5
      }
    }
  }
}

# Whether it is highly resilient is known after apply.
resource "google_composer_environment" "resilience" {
  name   = "resilience"
  region = "europe-west3"

  config {
    software_config {
      image_version = "composer-3-airflow-2"
    }

    resilience_mode = terraform_data.known_later.id == "" ? "STANDARD_RESILIENCE" : "HIGH_RESILIENCE"
  }
}
