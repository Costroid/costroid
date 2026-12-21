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

resource "google_compute_instance" "desk" {
  name         = "desk"
  machine_type = "n1-standard-8"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 100
      type  = "pd-ssd"
    }
  }
  guest_accelerator {
    type  = "nvidia-tesla-t4-vws"
    count = 1
  }
  scheduling {
    on_host_maintenance = "TERMINATE"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "old" {
  name         = "old"
  machine_type = "n1-standard-8"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 100
      type  = "pd-ssd"
    }
  }
  guest_accelerator {
    type  = "nvidia-tesla-k80"
    count = 1
  }
  scheduling {
    on_host_maintenance = "TERMINATE"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "sized" {
  name         = "sized"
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
    count = length(google_compute_address.seed.address) > 0 ? 1 : 2
  }
  scheduling {
    on_host_maintenance = "TERMINATE"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "v100" {
  name         = "v100"
  machine_type = "n1-standard-8"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 100
      type  = "pd-ssd"
    }
  }
  guest_accelerator {
    type  = "nvidia-tesla-v100"
    count = 1
  }
  scheduling {
    on_host_maintenance = "TERMINATE"
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_address" "seed" {
  name   = "seed"
  region = "europe-west3"
}
