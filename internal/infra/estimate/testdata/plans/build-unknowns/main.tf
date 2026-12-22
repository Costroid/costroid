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

# What a value comes to is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_cloudbuild_trigger" "machine" {
  name     = "machine"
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
      machine_type = length(google_compute_network.seed.id) > 0 ? "E2_MEDIUM" : "E2_HIGHCPU_8"
    }
  }
}

resource "google_cloudbuild_trigger" "place" {
  name     = "place"
  location = length(google_compute_network.seed.id) > 0 ? "europe-west3" : "global"
  webhook_config {
    secret = "projects/costroid-example/secrets/hook/versions/1"
  }
  build {
    step {
      name = "gcr.io/cloud-builders/docker"
      args = ["build", "."]
    }
    options {
      machine_type = "E2_HIGHCPU_8"
    }
  }
}

# Its pool is not in the plan.
resource "google_cloudbuild_trigger" "shared" {
  name     = "shared"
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
      worker_pool = "projects/costroid-other/locations/europe-west3/workerPools/shared"
    }
  }
}

# A machine the pricing page does not name.
resource "google_cloudbuild_trigger" "other" {
  name     = "other"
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
      machine_type = "E2_HIGHCPU_64"
    }
  }
}

resource "google_cloudbuild_worker_pool" "later" {
  name     = "later"
  location = "europe-west3"
  worker_config {
    machine_type = length(google_compute_network.seed.id) > 0 ? "e2-standard-2" : "e2-standard-4"
  }
}

# Names no machine.
resource "google_cloudbuild_worker_pool" "unnamed" {
  name     = "unnamed"
  location = "europe-west3"
}

resource "google_cloudbuild_worker_pool" "old" {
  name     = "old"
  location = "europe-west3"
  worker_config {
    machine_type = "n1-standard-1"
  }
}

resource "google_clouddeploy_delivery_pipeline" "target" {
  name     = "target"
  location = "europe-west3"
  serial_pipeline {
    stages {
      target_id = length(google_compute_network.seed.id) > 0 ? "staging" : "production"
    }
  }
}

resource "google_clouddeploy_delivery_pipeline" "two" {
  name     = "two"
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

resource "google_clouddeploy_delivery_pipeline" "zoned" {
  name      = "zoned"
  location  = "europe-west3"
  suspended = length(google_compute_network.seed.id) > 0
  serial_pipeline {
    stages {
      target_id = "staging"
    }
    stages {
      target_id = "production"
    }
  }
}
