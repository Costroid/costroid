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

resource "google_compute_instance" "train" {
  name         = "train"
  machine_type = "a2-ultragpu-1g"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 100
      type  = "pd-ssd"
    }
  }
  scheduling {
    on_host_maintenance = "TERMINATE"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "batch" {
  name         = "batch"
  machine_type = "g2-standard-24"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 200
      type  = "pd-balanced"
    }
  }
  scheduling {
    provisioning_model  = "SPOT"
    preemptible         = true
    automatic_restart   = false
    on_host_maintenance = "TERMINATE"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "render" {
  name         = "render"
  machine_type = "n1-standard-8"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 100
      type  = "pd-ssd"
    }
  }
  guest_accelerator {
    type  = "nvidia-tesla-t4"
    count = 2
  }
  scheduling {
    provisioning_model  = "SPOT"
    preemptible         = true
    automatic_restart   = false
    on_host_maintenance = "TERMINATE"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "legacy" {
  name         = "legacy"
  machine_type = "n1-standard-4"
  zone         = "me-west1-b"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 100
      type  = "pd-ssd"
    }
  }
  guest_accelerator {
    type  = "nvidia-tesla-p100"
    count = 1
  }
  scheduling {
    on_host_maintenance = "TERMINATE"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance_template" "score" {
  name_prefix  = "score-"
  machine_type = "n1-standard-4"
  disk {
    source_image = "debian-cloud/debian-12"
    disk_size_gb = 50
    disk_type    = "pd-ssd"
    boot         = true
  }
  disk {
    type         = "SCRATCH"
    disk_type    = "local-ssd"
    disk_size_gb = 375
    interface    = "NVME"
  }
  disk {
    type         = "SCRATCH"
    disk_type    = "local-ssd"
    disk_size_gb = 375
    interface    = "NVME"
  }
  guest_accelerator {
    type  = "nvidia-tesla-t4"
    count = 1
  }
  scheduling {
    on_host_maintenance = "TERMINATE"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_region_instance_group_manager" "score" {
  name               = "score"
  region             = "europe-west3"
  base_instance_name = "score"
  target_size        = 3
  version {
    instance_template = google_compute_instance_template.score.self_link_unique
  }
}

resource "google_container_cluster" "ml" {
  name                     = "ml"
  location                 = "europe-west3"
  node_locations           = ["europe-west3-a"]
  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}

resource "google_container_node_pool" "a100" {
  name       = "a100"
  cluster    = google_container_cluster.ml.id
  node_count = 2
  node_config {
    machine_type = "a2-highgpu-1g"
    guest_accelerator {
      type  = "nvidia-tesla-a100"
      count = 1
    }
    ephemeral_storage_local_ssd_config {
      local_ssd_count = 1
    }
  }
}

resource "google_container_node_pool" "t4" {
  name       = "t4"
  cluster    = google_container_cluster.ml.id
  node_count = 1
  node_config {
    machine_type = "n1-standard-4"
    guest_accelerator {
      type  = "nvidia-tesla-t4"
      count = 1
    }
  }
}
