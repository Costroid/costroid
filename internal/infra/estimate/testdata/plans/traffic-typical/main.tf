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

resource "google_compute_instance" "api" {
  name         = "api"
  machine_type = "n2-standard-2"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 50
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "israel" {
  name         = "israel"
  machine_type = "n2-standard-2"
  zone         = "me-west1-b"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 50
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "brazil" {
  name         = "brazil"
  machine_type = "n2-standard-2"
  zone         = "southamerica-east1-a"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 50
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "quiet" {
  name         = "quiet"
  machine_type = "n2-standard-2"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 50
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance_template" "web" {
  name_prefix  = "web-"
  machine_type = "n2-standard-2"
  disk {
    source_image = "debian-cloud/debian-12"
    disk_type    = "pd-balanced"
    disk_size_gb = 50
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_region_instance_group_manager" "web" {
  name               = "web"
  base_instance_name = "web"
  target_size        = 2
  version {
    instance_template = google_compute_instance_template.web.self_link_unique
  }
}

resource "google_compute_region_instance_group_manager" "south" {
  name               = "south"
  base_instance_name = "south"
  region             = "southamerica-east1"
  target_size        = 2
  version {
    instance_template = google_compute_instance_template.web.self_link_unique
  }
}

resource "google_compute_instance_group_manager" "batch" {
  name               = "batch"
  base_instance_name = "batch"
  zone               = "southamerica-east1-b"
  target_size        = 2
  version {
    instance_template = google_compute_instance_template.web.self_link_unique
  }
}

resource "google_container_cluster" "main" {
  name                     = "main"
  location                 = "southamerica-east1-a"
  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}

resource "google_container_node_pool" "main" {
  name       = "main"
  cluster    = google_container_cluster.main.id
  node_count = 1
  node_config {
    machine_type = "n2-standard-2"
    disk_type    = "pd-balanced"
    disk_size_gb = 50
  }
}
