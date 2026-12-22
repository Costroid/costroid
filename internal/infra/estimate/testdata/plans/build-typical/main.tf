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

# Runs on the standard machine, which its build does not name.
resource "google_cloudbuild_trigger" "standard" {
  name     = "standard"
  location = "global"
  webhook_config {
    secret = "projects/costroid-example/secrets/hook/versions/1"
  }
  build {
    step {
      name = "gcr.io/cloud-builders/docker"
      args = ["build", "."]
    }
    options {
      logging = "CLOUD_LOGGING_ONLY"
    }
  }
}

resource "google_cloudbuild_trigger" "medium" {
  name     = "medium"
  location = "global"
  webhook_config {
    secret = "projects/costroid-example/secrets/hook/versions/1"
  }
  build {
    step {
      name = "gcr.io/cloud-builders/docker"
      args = ["build", "."]
    }
    options {
      machine_type = "E2_MEDIUM"
    }
  }
}

# N1 machines cost what E2 ones do, here at the price of the region.
resource "google_cloudbuild_trigger" "large" {
  name     = "large"
  location = "europe-west3"
  webhook_config {
    secret = "projects/costroid-example/secrets/hook/versions/1"
  }
  build {
    step {
      name = "gcr.io/cloud-builders/docker"
      args = ["build", "."]
    }
    options {
      machine_type = "N1_HIGHCPU_8"
      disk_size_gb = 101
    }
  }
}

resource "google_cloudbuild_trigger" "wide" {
  name     = "wide"
  location = "europe-west3"
  webhook_config {
    secret = "projects/costroid-example/secrets/hook/versions/1"
  }
  build {
    step {
      name = "gcr.io/cloud-builders/docker"
      args = ["build", "."]
    }
    options {
      machine_type = "E2_HIGHCPU_32"
      disk_size_gb = 100
    }
  }
}

# Its builds run in the pool.
resource "google_cloudbuild_trigger" "pooled" {
  name     = "pooled"
  location = "europe-west3"
  webhook_config {
    secret = "projects/costroid-example/secrets/hook/versions/1"
  }
  build {
    step {
      name = "gcr.io/cloud-builders/docker"
      args = ["build", "."]
    }
    options {
      worker_pool = google_cloudbuild_worker_pool.e2.id
    }
  }
}

resource "google_cloudbuild_worker_pool" "e2" {
  name     = "e2"
  location = "europe-west3"
  worker_config {
    machine_type = "e2-highmem-8"
    disk_size_gb = 101
  }
}

resource "google_cloudbuild_worker_pool" "n2d" {
  name     = "n2d"
  location = "europe-west3"
  worker_config {
    machine_type = "n2d-standard-32"
  }
}

resource "google_cloudbuild_worker_pool" "c3" {
  name     = "c3"
  location = "me-west1"
  worker_config {
    machine_type = "c3-highcpu-22"
  }
}

# Deploys to two targets at once.
resource "google_clouddeploy_target" "everywhere" {
  name     = "everywhere"
  location = "europe-west3"
  multi_target {
    target_ids = ["staging", "production"]
  }
}

resource "google_clouddeploy_target" "staging" {
  name     = "staging"
  location = "europe-west3"
  run {
    location = "projects/costroid-example/locations/europe-west3"
  }
}

# The first of the account with several targets is free.
resource "google_clouddeploy_delivery_pipeline" "api" {
  name     = "api"
  location = "europe-west3"
  serial_pipeline {
    stages {
      target_id = "staging"
    }
    stages {
      target_id = "production"
    }
  }
}

resource "google_clouddeploy_delivery_pipeline" "batch" {
  name     = "batch"
  location = "europe-west3"
  serial_pipeline {
    stages {
      target_id = google_clouddeploy_target.everywhere.name
    }
  }
}

resource "google_clouddeploy_delivery_pipeline" "one" {
  name     = "one"
  location = "europe-west3"
  serial_pipeline {
    stages {
      target_id = google_clouddeploy_target.staging.name
    }
  }
}

resource "google_clouddeploy_delivery_pipeline" "paused" {
  name      = "paused"
  location  = "europe-west3"
  suspended = true
  serial_pipeline {
    stages {
      target_id = "staging"
    }
    stages {
      target_id = "production"
    }
  }
}

resource "google_clouddeploy_delivery_pipeline" "shop" {
  name     = "shop"
  location = "europe-west3"
  serial_pipeline {
    stages {
      target_id = "staging"
    }
    stages {
      target_id = "production"
    }
  }
}
