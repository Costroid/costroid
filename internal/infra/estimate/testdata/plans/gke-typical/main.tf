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

resource "google_container_cluster" "prod" {
  name                     = "prod"
  location                 = "europe-west3"
  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}

resource "google_container_node_pool" "general" {
  name       = "general"
  cluster    = google_container_cluster.prod.id
  location   = "europe-west3"
  node_count = 2
  node_config {
    machine_type = "n2-standard-8"
    disk_size_gb = 200
    disk_type    = "pd-ssd"
  }
}

resource "google_container_node_pool" "batch" {
  name     = "batch"
  cluster  = google_container_cluster.prod.id
  location = "europe-west3"
  autoscaling {
    min_node_count = 1
    max_node_count = 10
  }
  node_config {
    machine_type = "e2-standard-4"
    spot         = true
  }
}

# The boot disk in the block that the provider prefers to disk_size_gb and
# disk_type.
resource "google_container_node_pool" "builds" {
  name       = "builds"
  cluster    = google_container_cluster.prod.id
  location   = "europe-west3"
  node_count = 1
  node_config {
    machine_type = "e2-standard-4"
    boot_disk {
      size_gb   = 500
      disk_type = "pd-ssd"
    }
  }
}

resource "google_container_cluster" "tools" {
  name                = "tools"
  location            = "europe-west3-a"
  initial_node_count  = 1
  deletion_protection = false
  node_config {
    machine_type = "n4-standard-2"
    boot_disk {
      size_gb                = 80
      disk_type              = "hyperdisk-balanced"
      provisioned_iops       = 6000
      provisioned_throughput = 300
    }
  }
}

# An N4 machine takes no Persistent Disk.
resource "google_container_node_pool" "hyperdisk" {
  name       = "hyperdisk"
  cluster    = google_container_cluster.prod.id
  location   = "europe-west3"
  node_count = 1
  node_config {
    machine_type = "n4-standard-4"
  }
}

# A private pool on sole-tenant nodes: google_compute_node_group prices its
# vCPUs and memory.
resource "google_container_node_pool" "sole" {
  name       = "sole"
  cluster    = google_container_cluster.prod.id
  location   = "europe-west3"
  node_count = 1
  network_config {
    enable_private_nodes = true
  }
  node_config {
    machine_type = "n2-standard-8"
    sole_tenant_config {
      node_affinity {
        key      = "compute.googleapis.com/node-group-name"
        operator = "IN"
        values   = ["licensed"]
      }
    }
  }
}

# Confidential nodes, and Google makes pools of its own.
resource "google_container_cluster" "grows" {
  name                     = "grows"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  confidential_nodes {
    enabled = true
  }
  private_cluster_config {
    enable_private_nodes = true
  }
  cluster_autoscaling {
    enabled = true
    resource_limits {
      resource_type = "cpu"
      maximum       = 64
    }
    resource_limits {
      resource_type = "memory"
      maximum       = 256
    }
  }
}

resource "google_container_node_pool" "grows" {
  name       = "grows"
  cluster    = google_container_cluster.grows.id
  location   = "europe-west3"
  node_count = 1
  node_config {
    machine_type = "n2d-standard-4"
  }
}

resource "google_container_node_pool" "queued" {
  name     = "queued"
  cluster  = google_container_cluster.prod.id
  location = "europe-west3"
  autoscaling {
    total_min_node_count = 1
    total_max_node_count = 4
  }
  node_config {
    machine_type = "g2-standard-4"
    flex_start   = true
  }
}
