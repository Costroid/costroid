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

resource "terraform_data" "known_later" {}

# Google picks its node type.
resource "google_memorystore_instance" "picked" {
  instance_id = "picked-cache"
  location    = "europe-west3"
  shard_count = 1
}

resource "google_memorystore_instance" "type" {
  instance_id = "type-cache"
  location    = "europe-west3"
  node_type   = length(terraform_data.known_later.id) > 0 ? "HIGHMEM_MEDIUM" : "STANDARD_SMALL"
  shard_count = 1
}

resource "google_memorystore_instance" "replicas" {
  instance_id   = "replicas-cache"
  location      = "europe-west3"
  node_type     = "HIGHMEM_MEDIUM"
  shard_count   = 1
  replica_count = length(terraform_data.known_later.id)
}

resource "google_memorystore_instance" "mode" {
  instance_id = "mode-cache"
  location    = "europe-west3"
  node_type   = "HIGHMEM_MEDIUM"
  shard_count = 1
  persistence_config {
    mode = length(terraform_data.known_later.id) > 0 ? "AOF" : "DISABLED"
  }
}

resource "google_redis_cluster" "type" {
  name        = "type-cluster"
  shard_count = 1
  node_type   = length(terraform_data.known_later.id) > 0 ? "REDIS_HIGHMEM_MEDIUM" : "REDIS_STANDARD_SMALL"
  psc_configs {
    network = "projects/costroid-example/global/networks/default"
  }
}
