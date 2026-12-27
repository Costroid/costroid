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

# An address in a rule of a gateway counts among the gateway's.
resource "google_compute_address" "partner" {
  name   = "partner"
  region = "europe-west3"
}

resource "google_compute_router_nat" "ruled" {
  name                               = "ruled"
  router                             = "ruled"
  region                             = "europe-west3"
  nat_ip_allocate_option             = "MANUAL_ONLY"
  nat_ips                            = ["projects/costroid-example/regions/europe-west3/addresses/nat-c"]
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"
  rules {
    rule_number = 100
    match       = "destination.ip == '203.0.113.7'"
    action {
      source_nat_active_ips = [google_compute_address.partner.self_link]
    }
  }
}

# Google charges for no static IPv6 address of a region.
resource "google_compute_address" "six" {
  name               = "six"
  region             = "europe-west3"
  ip_version         = "IPV6"
  ipv6_endpoint_type = "VM"
  subnetwork         = "projects/costroid-example/regions/europe-west3/subnetworks/default"
}

# An address on a VM made from a template is priced with the VM.
resource "google_compute_address" "made" {
  name   = "made"
  region = "europe-west3"
}

resource "google_compute_instance_template" "made" {
  machine_type = "e2-small"
  disk {
    source_image = "debian-cloud/debian-13"
    disk_size_gb = 10
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance_from_template" "made" {
  name                     = "made"
  zone                     = "europe-west3-a"
  source_instance_template = google_compute_instance_template.made.self_link_unique
  network_interface {
    network = "default"
    access_config {
      nat_ip = google_compute_address.made.address
    }
  }
}

# Google counts the rules of each project apart.
resource "google_compute_forwarding_rule" "other_project" {
  name       = "other-project"
  project    = "costroid-example-2"
  target     = "projects/costroid-example-2/regions/europe-west3/targetPools/service"
  port_range = "443"
}
