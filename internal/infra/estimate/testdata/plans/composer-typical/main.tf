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

resource "google_composer_environment" "reports" {
  name   = "reports"
  region = "europe-west3"

  config {
    software_config {
      image_version = "composer-2.9.7-airflow-2.9.3"
    }

    environment_size = "ENVIRONMENT_SIZE_SMALL"

    workloads_config {
      scheduler {
        cpu        = 0.5
        memory_gb  = 1.875
        storage_gb = 1
        count      = 1
      }
      web_server {
        cpu        = 0.5
        memory_gb  = 1.875
        storage_gb = 2
      }
      worker {
        cpu        = 0.5
        memory_gb  = 3.75
        storage_gb = 3
        min_count  = 2
        max_count  = 6
      }
    }
  }
}

resource "google_composer_environment" "ledger" {
  name   = "ledger"
  region = "europe-west3"

  config {
    software_config {
      image_version = "composer-2.9.7-airflow-2.9.3"
    }

    environment_size = "ENVIRONMENT_SIZE_MEDIUM"
    resilience_mode  = "HIGH_RESILIENCE"

    workloads_config {
      scheduler {
        cpu        = 2
        memory_gb  = 7.5
        storage_gb = 5
        count      = 2
      }
      web_server {
        cpu        = 2
        memory_gb  = 7.5
        storage_gb = 5
      }
      worker {
        cpu        = 2
        memory_gb  = 7.5
        storage_gb = 5
        min_count  = 2
        max_count  = 6
      }
      triggerer {
        cpu       = 1
        memory_gb = 1
        count     = 2
      }
    }
  }
}

resource "google_composer_environment" "events" {
  name   = "events"
  region = "europe-west3"

  config {
    software_config {
      image_version = "composer-3-airflow-2"
    }

    environment_size = "ENVIRONMENT_SIZE_LARGE"
    resilience_mode  = "HIGH_RESILIENCE"
  }
}

resource "google_composer_environment" "nightly" {
  name   = "nightly"
  region = "europe-west3"

  config {
    software_config {
      image_version = "composer-3-airflow-2"
    }

    environment_size = "ENVIRONMENT_SIZE_SMALL"
  }
}

resource "google_composer_user_workloads_config_map" "settings" {
  name        = "settings"
  region      = "europe-west3"
  environment = google_composer_environment.events.name
  data        = { mode = "fast" }
}
