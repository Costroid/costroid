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

resource "google_dataproc_cluster" "jobs" {
  name   = "jobs"
  region = "europe-west3"
  cluster_config {
    gce_cluster_config {
      zone             = "europe-west3-a"
      internal_ip_only = true
    }
    master_config {
      num_instances = 3
      machine_type  = "n2-standard-4"
      disk_config {
        boot_disk_type    = "pd-ssd"
        boot_disk_size_gb = 100
      }
    }
    worker_config {
      num_instances = 4
      machine_type  = "n2-highmem-8"
      disk_config {
        boot_disk_type    = "pd-balanced"
        boot_disk_size_gb = 200
        num_local_ssds    = 2
      }
    }
    # Spot VMs, of the workers' machine type.
    preemptible_worker_config {
      num_instances = 6
      disk_config {
        boot_disk_size_gb = 150
        num_local_ssds    = 1
      }
    }
    autoscaling_config {
      policy_uri = google_dataproc_autoscaling_policy.busy.name
    }
  }
}

resource "google_dataproc_autoscaling_policy" "busy" {
  policy_id = "busy"
  location  = "europe-west3"
  worker_config {
    min_instances = 4
    max_instances = 10
  }
  basic_algorithm {
    yarn_config {
      graceful_decommission_timeout = "30s"
      scale_up_factor               = 0.5
      scale_down_factor             = 0.5
    }
  }
}

resource "google_dataproc_job" "count" {
  region = "europe-west3"
  placement {
    cluster_name = google_dataproc_cluster.jobs.name
  }
  pyspark_config {
    main_python_file_uri = "gs://example/count.py"
  }
}

# One node, which is the master.
resource "google_dataproc_cluster" "single" {
  name   = "single"
  region = "europe-west3"
  cluster_config {
    engine = "LIGHTNING"
    gce_cluster_config {
      internal_ip_only = true
    }
    master_config {
      machine_type = "e2-standard-8"
      disk_config {
        attached_disk_config {
          disk_size_gb = 500
          type         = "hyperdisk-balanced"
        }
      }
    }
    software_config {
      override_properties = {
        "dataproc:dataproc.allow.zero.workers" = "true"
      }
    }
  }
}

# Its secondary workers are standard VMs, and it names no number of workers.
resource "google_dataproc_cluster" "steady" {
  name   = "steady"
  region = "europe-west3"
  cluster_config {
    master_config {
      machine_type = "e2-standard-4"
    }
    worker_config {
      machine_type = "n2d-standard-8"
    }
    preemptible_worker_config {
      num_instances  = 2
      preemptibility = "NON_PREEMPTIBLE"
    }
  }
}

# An N4 machine takes no Persistent Disk.
resource "google_dataproc_cluster" "hyperdisk" {
  name   = "hyperdisk"
  region = "europe-west3"
  cluster_config {
    master_config {
      num_instances = 1
      machine_type  = "n4-standard-4"
    }
    worker_config {
      num_instances = 2
      machine_type  = "n4-standard-4"
    }
  }
}

# Its secondary workers have the workers' boot disk, of 1,000 GiB at the most.
resource "google_dataproc_cluster" "disks" {
  name   = "disks"
  region = "europe-west3"
  cluster_config {
    worker_config {
      num_instances = 2
      machine_type  = "n2-standard-4"
      disk_config {
        boot_disk_type    = "pd-ssd"
        boot_disk_size_gb = 2000
      }
    }
    preemptible_worker_config {
      num_instances = 10
    }
  }
}

# A group of nodes for the drivers of its jobs.
resource "google_dataproc_cluster" "drivers" {
  name   = "drivers"
  region = "europe-west3"
  cluster_config {
    master_config {
      machine_type = "n2-standard-4"
    }
    worker_config {
      num_instances = 2
      machine_type  = "n2-standard-4"
    }
    auxiliary_node_groups {
      node_group {
        roles = ["DRIVER"]
        node_group_config {
          num_instances = 5
          machine_type  = "n2-standard-8"
        }
      }
    }
  }
}
