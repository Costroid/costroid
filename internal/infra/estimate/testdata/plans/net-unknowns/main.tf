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

resource "google_compute_forwarding_rule" "internal" {
  name                  = "internal"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = "projects/costroid-example/regions/europe-west3/targetHttpProxies/internal"
  port_range            = "80"
  network               = "default"
}

resource "google_compute_router_nat" "auto" {
  name                               = "auto"
  router                             = "auto"
  region                             = "europe-west3"
  nat_ip_allocate_option             = "AUTO_ONLY"
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"
}

resource "google_compute_address" "bastion" {
  name = "bastion"
}

resource "google_compute_instance" "bastion" {
  name         = "bastion"
  machine_type = "e2-small"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
    }
  }
  network_interface {
    network = "default"
    access_config {
      nat_ip = google_compute_address.bastion.address
    }
  }
}
