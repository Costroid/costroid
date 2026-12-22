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
  access_token = "invented-token"
}

resource "google_bigtable_instance" "events" {
  name = "events"

  cluster {
    cluster_id = "events-a"
    zone       = "europe-west3-a"
    num_nodes  = 1
  }
}

resource "google_bigtable_table" "events" {
  name          = "events"
  instance_name = google_bigtable_instance.events.name
}
