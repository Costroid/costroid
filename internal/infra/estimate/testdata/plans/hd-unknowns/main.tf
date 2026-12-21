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

resource "google_compute_disk" "unstated" {
  name = "unstated"
  type = "hyperdisk-balanced"
  size = 100
}

resource "google_compute_disk" "slow" {
  name = "slow"
  type = "hyperdisk-throughput"
  size = 4096
}

resource "google_compute_disk" "pooled" {
  name                   = "pooled"
  type                   = "hyperdisk-balanced"
  size                   = 100
  provisioned_iops       = 3000
  provisioned_throughput = 140
  storage_pool           = "projects/costroid-example/zones/europe-west3-a/storagePools/shared"
}

resource "google_compute_disk" "elsewhere" {
  name                   = "elsewhere"
  type                   = "hyperdisk-ml"
  size                   = 500
  provisioned_throughput = 2400
  zone                   = "me-west1-b"
}

resource "google_compute_region_disk" "twin" {
  name                   = "twin"
  type                   = "hyperdisk-balanced-high-availability"
  size                   = 200
  region                 = "europe-west3"
  replica_zones          = ["europe-west3-a", "europe-west3-b"]
  provisioned_throughput = 140
}

resource "google_compute_instance" "app" {
  name         = "app"
  machine_type = "n2-standard-80"
  boot_disk {
    initialize_params {
      image            = "debian-cloud/debian-12"
      size             = 100
      type             = "hyperdisk-extreme"
      provisioned_iops = 40000
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance_template" "pool" {
  name_prefix  = "pool-"
  machine_type = "n4-standard-4"
  disk {
    source_image     = "debian-cloud/debian-12"
    disk_type        = "hyperdisk-balanced"
    disk_size_gb     = 100
    provisioned_iops = 6000
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_region_instance_group_manager" "pool" {
  name               = "pool"
  base_instance_name = "pool"
  target_size        = 2
  version {
    instance_template = google_compute_instance_template.pool.self_link_unique
  }
}

resource "google_container_cluster" "main" {
  name                     = "main"
  location                 = "europe-west3-a"
  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}

resource "google_container_node_pool" "n4" {
  name       = "n4"
  cluster    = google_container_cluster.main.id
  node_count = 1
  node_config {
    machine_type = "n4-standard-4"
    disk_type    = "hyperdisk-balanced"
    disk_size_gb = 100
  }
}
