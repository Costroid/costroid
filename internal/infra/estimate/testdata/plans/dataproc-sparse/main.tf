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

# A cluster with a GPU on its master and one spot worker.
resource "google_dataproc_cluster" "gpu_master" {
  name   = "gpu-master"
  region = "europe-west3"

  cluster_config {
    master_config {
      num_instances = 1
      machine_type  = "n1-standard-4"

      accelerators {
        accelerator_type  = "nvidia-tesla-t4"
        accelerator_count = 1
      }
    }

    worker_config {
      num_instances = 2
      machine_type  = "n2-standard-4"
    }

    preemptible_worker_config {
      num_instances = 1
    }
  }
}
