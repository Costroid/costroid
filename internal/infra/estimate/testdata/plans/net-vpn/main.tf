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

# An HA VPN gateway with its two tunnels, to a router outside Google Cloud.
resource "google_compute_ha_vpn_gateway" "office" {
  name    = "office"
  network = "main"
}

resource "google_compute_external_vpn_gateway" "office" {
  name            = "office-router"
  redundancy_type = "SINGLE_IP_INTERNALLY_REDUNDANT"
  interface {
    id         = 0
    ip_address = "203.0.113.10"
  }
}

resource "google_compute_router" "office" {
  name    = "office"
  network = "main"
  bgp {
    asn = 64514
  }
}

resource "google_compute_vpn_tunnel" "office" {
  count                           = 2
  name                            = "office-${count.index}"
  vpn_gateway                     = google_compute_ha_vpn_gateway.office.id
  vpn_gateway_interface           = count.index
  peer_external_gateway           = google_compute_external_vpn_gateway.office.id
  peer_external_gateway_interface = 0
  router                          = google_compute_router.office.id
  shared_secret                   = "invented-secret"
}

resource "google_compute_router_interface" "office" {
  name       = "office"
  router     = google_compute_router.office.name
  ip_range   = "169.254.0.1/30"
  vpn_tunnel = google_compute_vpn_tunnel.office[0].name
}

resource "google_compute_router_peer" "office" {
  name            = "office"
  router          = google_compute_router.office.name
  interface       = google_compute_router_interface.office.name
  peer_ip_address = "169.254.0.2"
  peer_asn        = 64515
}

# A classic gateway in another region, with the three rules it needs.
resource "google_compute_vpn_gateway" "branch" {
  name    = "branch"
  network = "main"
  region  = "me-west1"
}

resource "google_compute_forwarding_rule" "branch" {
  for_each    = { esp = null, udp500 = "500", udp4500 = "4500" }
  name        = "branch-${each.key}"
  region      = "me-west1"
  ip_protocol = each.key == "esp" ? "ESP" : "UDP"
  port_range  = each.value
  ip_address  = "203.0.113.20"
  target      = each.key == "esp" ? "projects/costroid-example/regions/me-west1/targetVpnGateways/branch" : google_compute_vpn_gateway.branch.id
}

resource "google_compute_vpn_tunnel" "branch" {
  name               = "branch"
  region             = "me-west1"
  peer_ip            = "15.0.0.120"
  shared_secret      = "invented-secret"
  target_vpn_gateway = google_compute_vpn_gateway.branch.id
}

resource "google_compute_route" "branch" {
  name                = "branch"
  network             = "main"
  dest_range          = "10.20.0.0/16"
  next_hop_vpn_tunnel = google_compute_vpn_tunnel.branch.id
}
