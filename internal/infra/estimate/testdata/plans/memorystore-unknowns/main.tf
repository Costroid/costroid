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

resource "terraform_data" "input" {
  input = { place = "europe-west3", tier = "STANDARD_HA", mode = "READ_REPLICAS_ENABLED", size = 5, machine = "e2-micro", count = 3 }
}

resource "google_redis_instance" "placeless" {
  name           = "placeless"
  memory_size_gb = 4
  region         = terraform_data.input.output.place
}

resource "google_redis_instance" "tier_later" {
  name           = "tier-later"
  memory_size_gb = 4
  region         = "europe-west3"
  tier           = terraform_data.input.output.tier
}

resource "google_redis_instance" "mode_later" {
  name               = "mode-later"
  memory_size_gb     = 5
  region             = "europe-west3"
  tier               = "STANDARD_HA"
  read_replicas_mode = terraform_data.input.output.mode
}

resource "google_redis_instance" "size_later" {
  name           = "size-later"
  memory_size_gb = terraform_data.input.output.size
  region         = "europe-west3"
}

resource "google_redis_instance" "replicas_later" {
  name               = "replicas-later"
  memory_size_gb     = 5
  region             = "europe-west3"
  tier               = "STANDARD_HA"
  read_replicas_mode = "READ_REPLICAS_ENABLED"
  replica_count      = terraform_data.input.output.count
}

resource "google_redis_instance" "elsewhere" {
  name           = "elsewhere"
  memory_size_gb = 4
  region         = "europe-west4"
}
