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

# No usage is stated, and the plan does not say how many instances run.
resource "google_cloud_run_v2_worker_pool" "main" {
  name     = "main"
  location = "europe-west3"

  template {
    containers {
      image = "europe-docker.pkg.dev/costroid-example/jobs/worker:1"
    }
  }
}
