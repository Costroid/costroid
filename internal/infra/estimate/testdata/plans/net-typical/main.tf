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

resource "google_compute_forwarding_rule" "service" {
  count      = 7
  name       = "service-${count.index}"
  target     = "projects/costroid-example/regions/europe-west3/targetPools/service-${count.index}"
  port_range = "443"
}

resource "google_compute_global_address" "edge" {
  name = "edge"
}

resource "google_compute_global_forwarding_rule" "edge" {
  name       = "edge"
  target     = "projects/costroid-example/global/targetHttpsProxies/edge"
  port_range = "443"
  ip_address = google_compute_global_address.edge.address
}

resource "google_compute_global_address" "reserved" {
  name = "reserved"
}

resource "google_compute_router_nat" "egress" {
  name                               = "egress"
  router                             = "egress"
  region                             = "europe-west3"
  nat_ip_allocate_option             = "MANUAL_ONLY"
  nat_ips                            = ["projects/costroid-example/regions/europe-west3/addresses/nat-a", "projects/costroid-example/regions/europe-west3/addresses/nat-b"]
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"
}

resource "google_compute_address" "nat" {
  count  = 2
  name   = "nat-${count.index}"
  region = "europe-west3"
}

resource "google_compute_router_nat" "reserved" {
  name                               = "reserved"
  router                             = "reserved"
  region                             = "europe-west3"
  nat_ip_allocate_option             = "MANUAL_ONLY"
  nat_ips                            = google_compute_address.nat[*].self_link
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"
}

resource "google_compute_address" "web" {
  name   = "web"
  region = "europe-west3"
}

resource "google_compute_instance" "web" {
  name         = "web"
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
      nat_ip = google_compute_address.web.address
    }
  }
}
