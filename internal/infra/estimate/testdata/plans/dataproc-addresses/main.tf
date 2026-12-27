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

# The plan does not say whether the nodes have external addresses, and the usage
# file says all have: 1 + 3 standard nodes and 2 Spot nodes.
resource "google_dataproc_cluster" "open" {
  name   = "open"
  region = "europe-west3"
  cluster_config {
    gce_cluster_config {
      zone = "europe-west3-a"
    }
    master_config {
      num_instances = 1
      machine_type  = "n2-standard-4"
      disk_config {
        boot_disk_type    = "pd-balanced"
        boot_disk_size_gb = 100
      }
    }
    worker_config {
      num_instances = 3
      machine_type  = "n2-standard-4"
      disk_config {
        boot_disk_type    = "pd-balanced"
        boot_disk_size_gb = 100
      }
    }
    preemptible_worker_config {
      num_instances  = 2
      preemptibility = "SPOT"
      disk_config {
        boot_disk_type    = "pd-balanced"
        boot_disk_size_gb = 100
      }
    }
  }
}

# Nobody says it for this one.
resource "google_dataproc_cluster" "asked" {
  name   = "asked"
  region = "europe-west3"
  cluster_config {
    gce_cluster_config {
      zone = "europe-west3-a"
    }
    master_config {
      num_instances = 1
      machine_type  = "n2-standard-4"
      disk_config {
        boot_disk_type    = "pd-balanced"
        boot_disk_size_gb = 100
      }
    }
    worker_config {
      num_instances = 2
      machine_type  = "n2-standard-4"
      disk_config {
        boot_disk_type    = "pd-balanced"
        boot_disk_size_gb = 100
      }
    }
  }
}

# The plan keeps these nodes to internal addresses.
resource "google_dataproc_cluster" "closed" {
  name   = "closed"
  region = "europe-west3"
  cluster_config {
    gce_cluster_config {
      zone             = "europe-west3-a"
      internal_ip_only = true
    }
    master_config {
      num_instances = 1
      machine_type  = "n2-standard-4"
      disk_config {
        boot_disk_type    = "pd-balanced"
        boot_disk_size_gb = 100
      }
    }
    worker_config {
      num_instances = 2
      machine_type  = "n2-standard-4"
      disk_config {
        boot_disk_type    = "pd-balanced"
        boot_disk_size_gb = 100
      }
    }
  }
}
