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

resource "google_filestore_instance" "home" {
  name     = "home"
  location = "europe-west3-a"
  tier     = "BASIC_HDD"
  file_shares {
    name        = "share"
    capacity_gb = 1024
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

resource "google_filestore_backup" "home" {
  name              = "home"
  location          = "europe-west3"
  source_instance   = google_filestore_instance.home.id
  source_file_share = "share"
}

resource "google_memcache_instance" "cache" {
  name       = "cache"
  region     = "europe-west3"
  node_count = 1
  node_config {
    cpu_count      = 1
    memory_size_mb = 1024
  }
}
