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

resource "google_memorystore_instance" "main" {
  instance_id = "main-cache"
  location    = "europe-west3"
  node_type   = "SHARED_CORE_NANO"
  shard_count = 1
}
