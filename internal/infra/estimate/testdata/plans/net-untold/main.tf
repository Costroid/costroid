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

resource "terraform_data" "settings" {
  input = "made with the plan"
}

# The target decides the price of a proxy load balancer's rule.
resource "google_compute_forwarding_rule" "target_untold" {
  name                  = "target-untold"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = terraform_data.settings.id
  port_range            = "80"
  network               = "default"
}

resource "google_compute_forwarding_rule" "scheme_untold" {
  name                  = "scheme-untold"
  load_balancing_scheme = terraform_data.settings.id
  target                = "projects/costroid-example/regions/europe-west3/targetHttpProxies/app"
  port_range            = "80"
}

# With no target told, a rule of a passthrough load balancer may stand before
# a VPN gateway.
resource "google_compute_forwarding_rule" "external_untold" {
  name       = "external-untold"
  target     = terraform_data.settings.id
  port_range = "80"
}

resource "google_compute_global_forwarding_rule" "target_untold" {
  name                  = "target-untold"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = terraform_data.settings.id
  port_range            = "80"
  subnetwork            = "projects/costroid-example/regions/europe-west3/subnetworks/main"
}

resource "google_compute_global_forwarding_rule" "scheme_untold" {
  name                  = "scheme-untold"
  load_balancing_scheme = terraform_data.settings.id
  target                = "projects/costroid-example/global/targetHttpProxies/site"
  port_range            = "80"
}

resource "google_compute_global_forwarding_rule" "subnet_untold" {
  name                  = "subnet-untold"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = "projects/costroid-example/global/targetHttpProxies/site"
  port_range            = "80"
  subnetwork            = terraform_data.settings.id
}
