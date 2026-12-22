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

# An internal application load balancer, whose rule runs proxies.
resource "google_compute_health_check" "app" {
  name = "app"
  http_health_check {
    port = 80
  }
}

resource "google_compute_region_backend_service" "app" {
  name                  = "app"
  load_balancing_scheme = "INTERNAL_MANAGED"
  protocol              = "HTTP"
  health_checks         = [google_compute_health_check.app.id]
}

resource "google_compute_region_url_map" "app" {
  name            = "app"
  default_service = google_compute_region_backend_service.app.id
}

resource "google_compute_region_target_http_proxy" "app" {
  name    = "app"
  url_map = google_compute_region_url_map.app.id
}

resource "google_compute_region_target_https_proxy" "app" {
  name             = "app"
  url_map          = google_compute_region_url_map.app.id
  ssl_certificates = ["app"]
}

resource "google_compute_forwarding_rule" "app" {
  name                  = "app"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = google_compute_region_target_http_proxy.app.id
  port_range            = "80"
  network               = "default"
}

resource "google_compute_forwarding_rule" "app_secure" {
  name                  = "app-secure"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = google_compute_region_target_https_proxy.app.id
  port_range            = "443"
  network               = "default"
}

# An external application load balancer in one region.
resource "google_compute_forwarding_rule" "public" {
  count                 = 2
  name                  = "public-${count.index}"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  target                = google_compute_region_target_https_proxy.app.id
  port_range            = "443"
  network               = "default"
}

# The proxy network load balancers, for TCP.
resource "google_compute_region_target_tcp_proxy" "queue" {
  name            = "queue"
  backend_service = google_compute_region_backend_service.app.id
}

resource "google_compute_forwarding_rule" "queue" {
  count                 = 7
  name                  = "queue-${count.index}"
  load_balancing_scheme = "INTERNAL_MANAGED"
  target                = google_compute_region_target_tcp_proxy.queue.id
  port_range            = tostring(5670 + count.index)
  network               = "default"
}

resource "google_compute_forwarding_rule" "queue_public" {
  name                  = "queue-public"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  target                = "projects/costroid-example/regions/europe-west3/targetTcpProxies/queue"
  port_range            = "5671"
  network               = "default"
}

# The passthrough load balancers, which share one count of rules.
resource "google_compute_forwarding_rule" "database" {
  name                  = "database"
  load_balancing_scheme = "INTERNAL"
  backend_service       = "projects/costroid-example/regions/europe-west3/backendServices/database"
  ports                 = ["5432"]
  network               = "default"
}

resource "google_compute_forwarding_rule" "game" {
  name            = "game"
  backend_service = "projects/costroid-example/regions/europe-west3/backendServices/game"
  ip_protocol     = "UDP"
  port_range      = "7777"
}

# A rule before a pool or a single VM is a passthrough load balancer's too.
resource "google_compute_target_pool" "legacy" {
  name = "legacy"
}

resource "google_compute_forwarding_rule" "legacy" {
  name       = "legacy"
  target     = google_compute_target_pool.legacy.id
  port_range = "80"
}

resource "google_compute_target_instance" "relay" {
  name     = "relay"
  instance = "projects/costroid-example/zones/europe-west3-a/instances/relay"
}

resource "google_compute_forwarding_rule" "relay" {
  name       = "relay"
  target     = google_compute_target_instance.relay.id
  port_range = "25"
}

# An endpoint of Private Service Connect, to a service another project
# publishes.
resource "google_compute_forwarding_rule" "partner" {
  name                  = "partner"
  load_balancing_scheme = ""
  target                = "projects/costroid-partner/regions/europe-west3/serviceAttachments/ledger"
  network               = "default"
  ip_address            = "projects/costroid-example/regions/europe-west3/addresses/partner"
}
