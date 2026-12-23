terraform {
  required_providers {
    google = { source = "hashicorp/google", version = "8.12.0" }
  }
}

# The provider block states no region, as in most published modules: the plan
# file holds none, whatever GOOGLE_REGION says. Every resource here but the
# last tells its place itself, or has one price in the whole world.
#
# No Google account: an invented token, which a plan with -refresh=false
# never sends.
provider "google" {
  project      = "costroid-example"
  access_token = "invented-token"
}

resource "google_secret_manager_secret" "token" {
  secret_id = "token"
  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "token" {
  secret      = google_secret_manager_secret.token.id
  secret_data = "invented"
}

resource "google_pubsub_topic" "orders" {
  name = "orders"
}

resource "google_compute_global_address" "unused" {
  name = "unused"
}

# The first rule of a project pays for five, whatever the region.
resource "google_compute_global_forwarding_rule" "shop" {
  name       = "shop"
  target     = "projects/costroid-example/global/targetHttpProxies/shop"
  port_range = "80"
}

resource "google_compute_global_forwarding_rule" "tickets" {
  name       = "tickets"
  target     = "projects/costroid-example/global/targetHttpProxies/tickets"
  port_range = "80"
}

resource "google_spanner_instance" "ledger" {
  name         = "ledger"
  display_name = "ledger"
  config       = "regional-europe-west3"
  num_nodes    = 1
}

resource "google_bigtable_instance" "events" {
  name = "events"
  cluster {
    cluster_id = "events"
    zone       = "europe-west3-a"
    num_nodes  = 1
  }
}

# A regional address: which region it is in, the plan does not tell.
resource "google_compute_address" "somewhere" {
  name = "somewhere"
}
