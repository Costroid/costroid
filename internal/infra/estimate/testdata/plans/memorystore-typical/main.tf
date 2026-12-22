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

resource "google_redis_instance" "sessions" {
  name           = "sessions"
  memory_size_gb = 4
  region         = "europe-west3"
}

resource "google_redis_instance" "jobs" {
  name           = "jobs"
  memory_size_gb = 5
  region         = "europe-west3"
  tier           = "BASIC"
}

resource "google_redis_instance" "catalog" {
  name           = "catalog"
  memory_size_gb = 10
  region         = "me-west1"
  tier           = "STANDARD_HA"
}

resource "google_redis_instance" "search" {
  name               = "search"
  memory_size_gb     = 11
  region             = "europe-west3"
  tier               = "STANDARD_HA"
  read_replicas_mode = "READ_REPLICAS_DISABLED"
}

resource "google_redis_instance" "feed" {
  name               = "feed"
  memory_size_gb     = 35
  region             = "europe-west3"
  tier               = "STANDARD_HA"
  read_replicas_mode = "READ_REPLICAS_ENABLED"
  replica_count      = 3
}

resource "google_redis_instance" "profiles" {
  name               = "profiles"
  memory_size_gb     = 36
  region             = "me-west1"
  tier               = "STANDARD_HA"
  read_replicas_mode = "READ_REPLICAS_ENABLED"
}

resource "google_redis_instance" "archive" {
  name           = "archive"
  memory_size_gb = 100
  region         = "europe-west3"
}

resource "google_redis_instance" "events" {
  name           = "events"
  memory_size_gb = 101
  region         = "europe-west3"
  tier           = "STANDARD_HA"
}

resource "google_redis_instance" "timeline" {
  name               = "timeline"
  memory_size_gb     = 120
  region             = "europe-west3"
  tier               = "STANDARD_HA"
  read_replicas_mode = "READ_REPLICAS_ENABLED"
  replica_count      = 1
}

resource "google_redis_instance" "small" {
  name               = "small"
  memory_size_gb     = 5
  region             = "europe-west3"
  tier               = "STANDARD_HA"
  read_replicas_mode = "READ_REPLICAS_ENABLED"
  replica_count      = 1
}
