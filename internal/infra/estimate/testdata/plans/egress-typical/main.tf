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

resource "google_compute_instance" "site" {
  name         = "site"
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
    access_config {}
  }
}

resource "google_compute_instance" "mirror" {
  name         = "mirror"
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
    access_config {
      network_tier = "STANDARD"
    }
  }
}

resource "google_compute_instance" "private" {
  name         = "private"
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
    access_config {}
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
    access_config {
    }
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

resource "google_compute_instance_template" "cheap" {
  name_prefix  = "cheap-"
  machine_type = "n2-standard-2"
  disk {
    source_image = "debian-cloud/debian-12"
    disk_type    = "pd-balanced"
    disk_size_gb = 50
  }
  network_interface {
    network = "default"
    access_config {
      network_tier = "STANDARD"
    }
  }
}

resource "google_compute_region_instance_group_manager" "cheap" {
  name               = "cheap"
  base_instance_name = "cheap"
  target_size        = 2
  version {
    instance_template = google_compute_instance_template.cheap.self_link_unique
  }
}

resource "google_container_cluster" "main" {
  name                     = "main"
  location                 = "europe-west3-a"
  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}

resource "google_container_node_pool" "main" {
  name       = "main"
  cluster    = google_container_cluster.main.id
  node_count = 2
  node_config {
    machine_type = "n2-standard-2"
    disk_type    = "pd-balanced"
    disk_size_gb = 50
  }
}
