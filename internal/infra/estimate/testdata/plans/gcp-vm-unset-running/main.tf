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

# terraform.tfstate has each VM as a running e2-standard-4 with no tag and
# Debian 12.
# The provider writes the storage pool of a boot disk as an empty text where
# there is none.
resource "google_compute_instance" "resized" {
  name                      = "resized"
  machine_type              = "e2-standard-8"
  allow_stopping_for_update = true
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 100
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
    access_config {}
  }
}

resource "google_compute_instance" "replaced" {
  name         = "replaced"
  machine_type = "e2-standard-4"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-13"
      size  = 100
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
    access_config {}
  }
}

resource "google_compute_instance" "tagged" {
  name         = "tagged"
  machine_type = "e2-standard-4"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 100
      type  = "pd-balanced"
    }
  }
  tags = ["web"]
  network_interface {
    network = "default"
    access_config {}
  }
}

# A VM that the change stops is charged for its disk alone.
resource "google_compute_instance" "night" {
  name           = "night"
  machine_type   = "e2-standard-4"
  desired_status = "TERMINATED"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 100
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
    access_config {}
  }
}

resource "google_compute_instance" "weekend" {
  name           = "weekend"
  machine_type   = "e2-standard-4"
  desired_status = "SUSPENDED"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 100
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
    access_config {
      nat_ip = "203.0.113.10"
    }
  }
}
