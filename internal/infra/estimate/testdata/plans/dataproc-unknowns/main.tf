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

# Dataproc picks its secondary workers' machines from the list.
resource "google_dataproc_cluster" "mixed" {
  name   = "mixed"
  region = "europe-west3"
  cluster_config {
    master_config {
      machine_type = "e2-standard-4"
    }
    worker_config {
      machine_type = "e2-standard-4"
    }
    preemptible_worker_config {
      num_instances = 4
      instance_flexibility_policy {
        instance_selection_list {
          machine_types = ["n2-standard-8", "n2d-standard-8"]
          rank          = 1
        }
      }
    }
  }
}

resource "google_dataproc_cluster" "gpu" {
  name   = "gpu"
  region = "europe-west3"
  cluster_config {
    master_config {
      machine_type = "e2-standard-4"
    }
    worker_config {
      machine_type = "n1-standard-8"
      accelerators {
        accelerator_type  = "nvidia-tesla-t4"
        accelerator_count = 1
      }
    }
  }
}

# A custom type, which is not priced.
resource "google_dataproc_cluster" "custom" {
  name   = "custom"
  region = "europe-west3"
  cluster_config {
    master_config {
      machine_type = "e2-standard-4"
    }
    worker_config {
      machine_type = "n2-custom-6-23040"
    }
  }
}

resource "google_dataproc_cluster" "type" {
  name   = "type"
  region = "europe-west3"
  cluster_config {
    worker_config {
      machine_type = length(terraform_data.known_later.id) > 0 ? "e2-standard-4" : "e2-standard-8"
    }
  }
}

resource "google_dataproc_cluster" "count" {
  name   = "count"
  region = "europe-west3"
  cluster_config {
    preemptible_worker_config {
      num_instances = length(terraform_data.known_later.id)
    }
  }
}

resource "google_dataproc_cluster" "on_gke" {
  name   = "on-gke"
  region = "europe-west3"
  virtual_cluster_config {
    kubernetes_cluster_config {
      kubernetes_namespace = "spark"
      kubernetes_software_config {
        component_version = {
          SPARK = "3.1-dataproc-7"
        }
      }
      gke_cluster_config {
        gke_cluster_target = "projects/costroid-example/locations/europe-west3/clusters/main"
      }
    }
  }
}

resource "google_dataproc_cluster" "master_type" {
  name   = "master-type"
  region = "europe-west3"
  cluster_config {
    master_config {
      machine_type = length(terraform_data.known_later.id) > 0 ? "e2-standard-4" : "e2-standard-8"
    }
  }
}

resource "google_dataproc_cluster" "numbers" {
  name   = "numbers"
  region = "europe-west3"
  cluster_config {
    master_config {
      num_instances = length(terraform_data.known_later.id) > 0 ? 3 : 1
    }
    worker_config {
      num_instances = length(terraform_data.known_later.id)
    }
    preemptible_worker_config {
      num_instances  = 2
      preemptibility = length(terraform_data.known_later.id) > 0 ? "SPOT" : "NON_PREEMPTIBLE"
    }
  }
}
