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

resource "google_compute_instance" "newer" {
  name         = "newer"
  machine_type = "c3-standard-4-lssd"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "windows" {
  name         = "windows"
  machine_type = "n2d-standard-2"
  boot_disk {
    initialize_params {
      image = "windows-cloud/windows-2022"
      size  = 50
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "trainer" {
  name         = "trainer"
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
    on_host_maintenance = "TERMINATE"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "amd" {
  name         = "amd"
  machine_type = "n2d-custom-2-24576-ext"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_disk" "restored" {
  name     = "restored"
  type     = "pd-balanced"
  snapshot = "projects/costroid-example/global/snapshots/nightly"
}

resource "google_compute_disk" "extreme" {
  name = "extreme"
  type = "hyperdisk-extreme"
  size = 500
}

resource "google_compute_instance_template" "batch" {
  name_prefix  = "batch-"
  machine_type = "n2-standard-2"
  disk {
    source_image = "debian-cloud/debian-12"
    boot         = true
  }
  scheduling {
    provisioning_model = "SPOT"
    preemptible        = true
    automatic_restart  = false
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance_group_manager" "batch" {
  name               = "batch"
  zone               = "europe-west3-a"
  base_instance_name = "batch"
  version {
    instance_template = google_compute_instance_template.batch.self_link_unique
  }
}
