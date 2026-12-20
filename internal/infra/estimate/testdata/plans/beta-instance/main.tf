terraform {
  required_providers {
    google      = { source = "hashicorp/google", version = "8.12.0" }
    google-beta = { source = "hashicorp/google-beta", version = "8.12.0" }
  }
}

# No Google account: an invented token, which a plan with -refresh=false
# never sends. The beta provider prices as the provider does.
provider "google" {
  project      = "costroid-example"
  region       = "europe-west3"
  zone         = "europe-west3-a"
  access_token = "invented-token"
}

provider "google-beta" {
  project      = "costroid-example"
  region       = "europe-west3"
  zone         = "europe-west3-a"
  access_token = "invented-token"
}

resource "google_compute_instance" "ga" {
  name         = "ga"
  machine_type = "n2-standard-2"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 20
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "beta" {
  provider     = google-beta
  name         = "beta"
  machine_type = "n2-standard-2"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 20
      type  = "pd-balanced"
    }
  }
  network_interface {
    network = "default"
  }
}
