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
  zone         = "europe-west3-a"
  access_token = "invented-token"
}

variable "units" {
  type    = number
  default = null
}

variable "none" {
  type    = number
  default = 0
}

locals {
  units = null
  none  = 0
}

resource "google_service_account" "new" {
  account_id = "worker"
}

module "shop" { source = "./m" }
module "shops" {
  source   = "./m"
  for_each = { a = 1 }
  none     = each.value - 1
}

# Each Spanner instance scales by its nodes, and terraform.tfstate has it under
# another display name. The plan states 0 processing units for all of them,
# where nobody set any: by a count, a for_each, a dynamic block, a variable, a
# local value and a module alike.
#
# Each Cloud Run service has another image than its state. least_ names what
# becomes of its fewest instances, which were 2, or none where it says so: a 0
# that is meant, one that is not known until the apply, and one nobody gives.
resource "google_spanner_instance" "counted" {
  config       = "regional-europe-west3"
  display_name = "Shop"
  edition      = "ENTERPRISE_PLUS"
  count        = 2

  autoscaling_config {
    autoscaling_limits {
      min_nodes = 3
      max_nodes = 8
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

resource "google_spanner_instance" "each" {
  config       = "regional-europe-west3"
  display_name = "Shop"
  edition      = "ENTERPRISE_PLUS"
  for_each     = toset(["x"])

  autoscaling_config {
    autoscaling_limits {
      min_nodes = 3
      max_nodes = 8
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

resource "google_spanner_instance" "dynamic" {
  config       = "regional-europe-west3"
  display_name = "Shop"
  edition      = "ENTERPRISE_PLUS"

  dynamic "autoscaling_config" {
    for_each = [1]
    content {
      autoscaling_limits {
        min_nodes = 3
        max_nodes = 8
      }
      autoscaling_targets {
        high_priority_cpu_utilization_percent = 65
        storage_utilization_percent           = 90
      }
    }
  }
}

resource "google_spanner_instance" "by_variable" {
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

resource "google_spanner_instance" "by_local" {
  config       = "regional-europe-west3"
  display_name = "Shop"
  edition      = "ENTERPRISE_PLUS"

  autoscaling_config {
    autoscaling_limits {
      min_nodes            = 3
      max_nodes            = 8
      min_processing_units = local.units
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

resource "google_cloud_run_v2_service" "least_constant" {
  name     = "least-constant"
  location = "europe-west3"

  template {
    scaling {
      max_instance_count = 5
      min_instance_count = 0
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

resource "google_cloud_run_v2_service" "least_variable" {
  name     = "least-variable"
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

resource "google_cloud_run_v2_service" "least_local" {
  name     = "least-local"
  location = "europe-west3"

  template {
    scaling {
      max_instance_count = 5
      min_instance_count = local.none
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

resource "google_cloud_run_v2_service" "least_removed" {
  name     = "least-removed"
  location = "europe-west3"

  template {
    scaling {
      max_instance_count = 5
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

resource "google_cloud_run_v2_service" "least_from_unset" {
  name     = "least-from-unset"
  location = "europe-west3"

  template {
    scaling {
      max_instance_count = 5
      min_instance_count = 0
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

resource "google_cloud_run_v2_service" "least_unset" {
  name     = "least-unset"
  location = "europe-west3"

  template {
    scaling {
      max_instance_count = 5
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

resource "google_cloud_run_v2_service" "least_raised" {
  name     = "least-raised"
  location = "europe-west3"

  template {
    scaling {
      max_instance_count = 5
      min_instance_count = 2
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

resource "google_cloud_run_v2_service" "least_unknown" {
  name     = "least-unknown"
  location = "europe-west3"

  template {
    scaling {
      max_instance_count = 5
      min_instance_count = length(google_service_account.new.unique_id)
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

resource "google_cloud_run_v2_worker_pool" "w" {
  name     = "w"
  location = "europe-west3"
  scaling { manual_instance_count = 3 }
  template {
    containers {
      image = "europe-docker.pkg.dev/shop/app/w:2"
      resources { limits = { cpu = "2", memory = "4Gi" } }
    }
  }
}
