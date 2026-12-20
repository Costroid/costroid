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

resource "google_compute_instance" "app" {
  name         = "app"
  machine_type = "n2-standard-4"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 50
      type  = "pd-balanced"
    }
  }
  scratch_disk {
    interface = "NVME"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "worker" {
  name         = "worker"
  machine_type = "n2-custom-4-40960-ext"
  zone         = "europe-west3-b"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 20
    }
  }
  scheduling {
    provisioning_model = "SPOT"
    preemptible        = true
    automatic_restart  = false
  }
  network_interface {
    network = "default"
    access_config {}
  }
}

resource "google_compute_instance" "small" {
  name         = "small"
  machine_type = "e2-micro"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
      type  = "pd-standard"
    }
  }
  network_interface {
    network = "default"
    access_config {}
  }
}

resource "google_compute_instance" "legacy" {
  name         = "legacy"
  machine_type = "custom-2-15360-ext"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_disk" "data" {
  name = "data"
  type = "pd-ssd"
  size = 200
}

resource "google_compute_disk" "fast" {
  name             = "fast"
  type             = "hyperdisk-balanced"
  size             = 100
  provisioned_iops = 5000
}

resource "google_compute_region_disk" "shared" {
  name          = "shared"
  type          = "pd-balanced"
  size          = 100
  region        = "europe-west3"
  replica_zones = ["europe-west3-a", "europe-west3-b"]
}

resource "google_compute_instance_template" "web" {
  name_prefix  = "web-"
  machine_type = "e2-standard-2"
  disk {
    source_image = "debian-cloud/debian-12"
    disk_size_gb = 20
    disk_type    = "pd-balanced"
    boot         = true
  }
  network_interface {
    network = "default"
    access_config {}
  }
}

resource "google_compute_region_instance_group_manager" "web" {
  name               = "web"
  region             = "europe-west3"
  base_instance_name = "web"
  target_size        = 3
  version {
    instance_template = google_compute_instance_template.web.self_link_unique
  }
}
