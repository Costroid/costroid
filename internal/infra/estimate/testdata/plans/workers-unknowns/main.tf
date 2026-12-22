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

# The number of instances is known after apply.
resource "google_cloud_run_v2_worker_pool" "count" {
  name     = "count"
  location = "europe-west3"

  scaling {
    manual_instance_count = length(terraform_data.known_later.id)
  }

  template {
    containers {
      image = "europe-docker.pkg.dev/costroid-example/jobs/worker:1"
    }
  }
}

# Nothing says how many instances a pool that scales by itself keeps.
resource "google_cloud_run_v2_worker_pool" "automatic" {
  name     = "automatic"
  location = "europe-west3"

  scaling {
    scaling_mode = "AUTOMATIC"
  }

  template {
    containers {
      image = "europe-docker.pkg.dev/costroid-example/jobs/worker:1"
    }
  }
}

# With a GPU.
resource "google_cloud_run_v2_worker_pool" "gpu" {
  name     = "gpu"
  location = "europe-west3"

  scaling {
    manual_instance_count = 1
  }

  template {
    containers {
      image = "europe-docker.pkg.dev/costroid-example/jobs/worker:1"

      resources {
        limits = {
          cpu              = "4"
          memory           = "16Gi"
          "nvidia.com/gpu" = "1"
        }
      }
    }
  }
}
