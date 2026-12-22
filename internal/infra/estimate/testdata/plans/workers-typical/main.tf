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

resource "google_cloud_run_v2_worker_pool" "queue" {
  name     = "queue"
  location = "europe-west3"

  scaling {
    manual_instance_count = 3
  }

  template {
    containers {
      image = "europe-docker.pkg.dev/costroid-example/jobs/worker:1"

      resources {
        limits = {
          cpu    = "2"
          memory = "4Gi"
        }
      }
    }
  }
}

resource "google_cloud_run_v2_worker_pool" "mail" {
  name     = "mail"
  location = "europe-west3"

  scaling {
    scaling_mode       = "AUTOMATIC"
    min_instance_count = 1
    max_instance_count = 10
  }

  template {
    containers {
      image = "europe-docker.pkg.dev/costroid-example/jobs/worker:1"

      resources {
        limits = {
          cpu    = "1"
          memory = "1Gi"
        }
      }
    }
  }
}

resource "google_cloud_run_v2_worker_pool" "quiet" {
  name     = "quiet"
  location = "europe-west3"

  scaling {
    scaling_mode       = "AUTOMATIC"
    min_instance_count = 2
    max_instance_count = 4
  }

  template {
    containers {
      image = "europe-docker.pkg.dev/costroid-example/jobs/worker:1"
    }
  }
}

resource "google_cloud_run_v2_worker_pool" "off" {
  name     = "off"
  location = "europe-west3"

  scaling {
    manual_instance_count = 0
  }

  template {
    containers {
      image = "europe-docker.pkg.dev/costroid-example/jobs/worker:1"
    }
  }
}

# Scales down to nothing, and no usage is stated.
resource "google_cloud_run_v2_worker_pool" "idle" {
  name     = "idle"
  location = "europe-west3"

  scaling {
    scaling_mode       = "AUTOMATIC"
    min_instance_count = 0
    max_instance_count = 4
  }

  template {
    containers {
      image = "europe-docker.pkg.dev/costroid-example/jobs/worker:1"
    }
  }
}

# Keeps one instance, and no usage is stated.
resource "google_cloud_run_v2_worker_pool" "floor" {
  name     = "floor"
  location = "europe-west3"

  scaling {
    scaling_mode       = "AUTOMATIC"
    min_instance_count = 1
    max_instance_count = 4
  }

  template {
    containers {
      image = "europe-docker.pkg.dev/costroid-example/jobs/worker:1"
    }
  }
}
