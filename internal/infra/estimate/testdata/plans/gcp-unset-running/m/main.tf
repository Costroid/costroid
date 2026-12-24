terraform {
  required_providers {
    google = { source = "hashicorp/google", version = "8.12.0" }
  }
}

variable "units" {
  type    = number
  default = null
}

variable "none" {
  type    = number
  default = 0
}

resource "google_spanner_instance" "in_module" {
  config       = "regional-europe-west3"
  display_name = "Shop"
  edition      = "ENTERPRISE_PLUS"

  autoscaling_config {
    autoscaling_limits {
      min_nodes            = 3
      max_nodes            = 8
      min_processing_units = var.units
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

resource "google_cloud_run_v2_service" "least_in_module" {
  name     = "least-in-module"
  location = "europe-west3"

  template {
    scaling {
      max_instance_count = 5
      min_instance_count = var.none
    }
    containers {
      image = "europe-docker.pkg.dev/shop/app/w:2"
      resources {
        limits   = { cpu = "1", memory = "1Gi" }
        cpu_idle = true
      }
    }
  }
}
