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

# An endpoint for the Google APIs.
resource "google_compute_global_forwarding_rule" "apis" {
  name                  = "apis"
  load_balancing_scheme = ""
  target                = "all-apis"
  network               = "projects/costroid-example/global/networks/main"
  ip_address            = "projects/costroid-example/global/addresses/apis"
}

resource "google_compute_global_forwarding_rule" "apis_perimeter" {
  name                  = "apisperimeter"
  load_balancing_scheme = ""
  target                = "vpc-sc"
  network               = "projects/costroid-example/global/networks/main"
  ip_address            = "projects/costroid-example/global/addresses/apis-perimeter"
}

# The provider reads a rule for the Google APIs that states no scheme as one of
# an external load balancer. Its target tells what it is.
resource "google_compute_global_forwarding_rule" "apis_plain" {
  name       = "apisplain"
  target     = "all-apis"
  network    = "projects/costroid-example/global/networks/main"
  ip_address = "projects/costroid-example/global/addresses/apis-plain"
}

resource "google_compute_url_map" "site" {
  name            = "site"
  default_service = google_compute_backend_bucket.site.id
}

# Cloud CDN serves this bucket, so the bucket is not free.
resource "google_compute_backend_bucket" "site" {
  name        = "site"
  bucket_name = "costroid-example-site"
  enable_cdn  = true
}

resource "google_compute_target_http_proxy" "site" {
  name    = "site"
  url_map = google_compute_url_map.site.id
}

resource "google_compute_target_https_proxy" "site" {
  name             = "site"
  url_map          = google_compute_url_map.site.id
  ssl_certificates = ["site"]
}

resource "google_compute_global_forwarding_rule" "site" {
  count      = 6
  name       = "site-${count.index}"
  target     = google_compute_target_http_proxy.site.id
  port_range = "80"
}

# An internal load balancer over two regions: a rule stands in the region of
# its subnet.
resource "google_compute_subnetwork" "frankfurt" {
  name          = "frankfurt"
  network       = "main"
  region        = "europe-west3"
  ip_cidr_range = "10.0.0.0/24"
}

resource "google_compute_global_forwarding_rule" "internal_frankfurt" {
  name                  = "internal-frankfurt"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = google_compute_target_http_proxy.site.id
  port_range            = "80"
  subnetwork            = google_compute_subnetwork.frankfurt.id
}

resource "google_compute_global_forwarding_rule" "internal_tel_aviv" {
  name                  = "internal-tel-aviv"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = google_compute_target_https_proxy.site.id
  port_range            = "443"
  subnetwork            = "projects/costroid-example/regions/me-west1/subnetworks/tel-aviv"
}

resource "google_compute_target_tcp_proxy" "queue" {
  name            = "queue"
  backend_service = "projects/costroid-example/global/backendServices/queue"
}

resource "google_compute_global_forwarding_rule" "queue" {
  count                 = 7
  name                  = "queue-${count.index}"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = google_compute_target_tcp_proxy.queue.id
  port_range            = tostring(5670 + count.index)
  subnetwork            = google_compute_subnetwork.frankfurt.id
}

resource "google_compute_global_forwarding_rule" "queue_tel_aviv" {
  name                  = "queue-tel-aviv"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = "projects/costroid-example/global/targetTcpProxies/queue"
  port_range            = "5671"
  subnetwork            = "projects/costroid-example/regions/me-west1/subnetworks/tel-aviv"
}

# Google counts the rules of each project apart.
resource "google_compute_global_forwarding_rule" "other_project" {
  name       = "other-project"
  project    = "costroid-example-2"
  target     = google_compute_target_http_proxy.site.id
  port_range = "80"
}
