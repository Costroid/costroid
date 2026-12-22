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

# What a value comes to is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_filestore_instance" "tier" {
  name     = "tier"
  location = "europe-west3-a"
  tier     = length(google_compute_network.seed.id) > 0 ? "BASIC_SSD" : "BASIC_HDD"
  file_shares {
    name        = "share"
    capacity_gb = 2048
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

resource "google_filestore_instance" "capacity" {
  name     = "capacity"
  location = "europe-west3-a"
  tier     = "BASIC_HDD"
  file_shares {
    name        = "share"
    capacity_gb = length(google_compute_network.seed.id) > 0 ? 2048 : 1024
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

resource "google_filestore_instance" "iops" {
  name     = "iops"
  location = "europe-west3-a"
  tier     = "ZONAL"
  file_shares {
    name        = "share"
    capacity_gb = 1024
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
  performance_config {
    fixed_iops {
      max_iops = length(google_compute_network.seed.id) > 0 ? 4000 : 5000
    }
  }
}

resource "google_memcache_instance" "nodes" {
  name       = "nodes"
  region     = "europe-west3"
  node_count = length(google_compute_network.seed.id) > 0 ? 2 : 1
  node_config {
    cpu_count      = 1
    memory_size_mb = 1024
  }
}

resource "google_memcache_instance" "memory" {
  name       = "memory"
  region     = "europe-west3"
  node_count = 1
  node_config {
    cpu_count      = 1
    memory_size_mb = length(google_compute_network.seed.id) > 0 ? 1024 : 8192
  }
}
