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

# Its output is known only after the apply.
resource "terraform_data" "later" {
  input = "later"
}

resource "google_workstations_workstation_cluster" "developers" {
  workstation_cluster_id = "developers"
  network                = "projects/costroid-example/global/networks/default"
  subnetwork             = "projects/costroid-example/regions/europe-west3/subnetworks/default"
  location               = "europe-west3"
}

resource "google_workstations_workstation_config" "backend" {
  workstation_config_id  = "backend"
  workstation_cluster_id = google_workstations_workstation_cluster.developers.workstation_cluster_id
  location               = "europe-west3"

  host {
    gce_instance {
      machine_type = "e2-standard-4"
      pool_size    = 2
    }
  }
}

resource "google_workstations_workstation_config" "frontend" {
  workstation_config_id  = "frontend"
  workstation_cluster_id = google_workstations_workstation_cluster.developers.workstation_cluster_id
  location               = "europe-west3"

  host {
    gce_instance {
      machine_type = "n2-standard-8"
    }
  }
}

resource "google_workstations_workstation_config" "no_hours" {
  workstation_config_id  = "no-hours"
  workstation_cluster_id = google_workstations_workstation_cluster.developers.workstation_cluster_id
  location               = "europe-west3"

  host {
    gce_instance {
      machine_type = "e2-standard-4"
    }
  }
}

resource "google_workstations_workstation_config" "pooled" {
  workstation_config_id  = "pooled"
  workstation_cluster_id = google_workstations_workstation_cluster.developers.workstation_cluster_id
  location               = "europe-west3"

  host {
    gce_instance {
      machine_type = "e2-standard-2"
      pool_size    = 1
    }
  }
}

resource "google_workstations_workstation_config" "unstated" {
  workstation_config_id  = "unstated"
  workstation_cluster_id = google_workstations_workstation_cluster.developers.workstation_cluster_id
  location               = "europe-west3"
}

resource "google_workstations_workstation_config" "custom" {
  workstation_config_id  = "custom"
  workstation_cluster_id = google_workstations_workstation_cluster.developers.workstation_cluster_id
  location               = "europe-west3"

  host {
    gce_instance {
      machine_type = "e2-custom-4-8192"
    }
  }
}

resource "google_workstations_workstation_config" "boosted" {
  workstation_config_id  = "boosted"
  workstation_cluster_id = google_workstations_workstation_cluster.developers.workstation_cluster_id
  location               = "europe-west3"

  host {
    gce_instance {
      machine_type = "n1-standard-8"

      accelerators {
        type  = "nvidia-tesla-t4"
        count = 1
      }

      boost_configs {
        id           = "large"
        machine_type = "n2-standard-16"
      }

      confidential_instance_config {
        enable_confidential_compute = true
      }
    }
  }
}

resource "google_workstations_workstation_config" "machine_later" {
  workstation_config_id  = "machine-later"
  workstation_cluster_id = google_workstations_workstation_cluster.developers.workstation_cluster_id
  location               = "europe-west3"

  host {
    gce_instance {
      machine_type = terraform_data.later.output
    }
  }
}

resource "google_network_services_gateway" "egress" {
  name       = "egress"
  location   = "europe-west3"
  type       = "SECURE_WEB_GATEWAY"
  ports      = [443]
  network    = "projects/costroid-example/global/networks/default"
  subnetwork = "projects/costroid-example/regions/europe-west3/subnetworks/default"
}

resource "google_network_services_gateway" "quiet" {
  name       = "quiet"
  location   = "europe-west3"
  type       = "SECURE_WEB_GATEWAY"
  ports      = [443]
  network    = "projects/costroid-example/global/networks/default"
  subnetwork = "projects/costroid-example/regions/europe-west3/subnetworks/default"
}

resource "google_network_services_gateway" "mesh" {
  name  = "mesh"
  type  = "OPEN_MESH"
  scope = "mesh"
  ports = [443]
}

resource "google_network_services_gateway" "type_later" {
  name  = "type-later"
  type  = terraform_data.later.output
  ports = [443]
}

resource "google_service_directory_namespace" "shop" {
  namespace_id = "shop"
  location     = "europe-west3"
}

resource "google_service_directory_namespace" "quiet" {
  namespace_id = "quiet"
  location     = "europe-west3"
}

resource "google_service_directory_service" "orders" {
  service_id = "orders"
  namespace  = google_service_directory_namespace.shop.id
}

resource "google_service_directory_endpoint" "orders" {
  count = 2

  endpoint_id = "orders-${count.index}"
  service     = google_service_directory_service.orders.id
  address     = "10.0.0.${count.index + 4}"
  port        = 443
}
