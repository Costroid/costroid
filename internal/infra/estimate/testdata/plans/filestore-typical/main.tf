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
    capacity_gb = 2048
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

resource "google_filestore_instance" "old" {
  name     = "old"
  location = "europe-west3-b"
  tier     = "STANDARD"
  file_shares {
    name        = "share"
    capacity_gb = 1500
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

# Below 1 TiB, an instance on hard disks pays a fee.
resource "google_filestore_instance" "small" {
  name     = "small"
  location = "europe-west3-a"
  tier     = "BASIC_HDD"
  file_shares {
    name        = "share"
    capacity_gb = 1023
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

resource "google_filestore_instance" "fast" {
  name     = "fast"
  location = "me-west1-a"
  tier     = "BASIC_SSD"
  file_shares {
    name        = "share"
    capacity_gb = 2560
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

resource "google_filestore_instance" "premium" {
  name     = "premium"
  location = "me-west1-a"
  tier     = "PREMIUM"
  file_shares {
    name        = "share"
    capacity_gb = 3000
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

resource "google_filestore_instance" "scale" {
  name     = "scale"
  location = "europe-west3-a"
  tier     = "HIGH_SCALE_SSD"
  file_shares {
    name        = "share"
    capacity_gb = 10240
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

resource "google_filestore_instance" "zonal" {
  name     = "zonal"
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
}

resource "google_filestore_instance" "regional" {
  name     = "regional"
  location = "europe-west3"
  tier     = "REGIONAL"
  file_shares {
    name        = "share"
    capacity_gb = 1536
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

resource "google_filestore_instance" "enterprise" {
  name     = "enterprise"
  location = "europe-west3"
  tier     = "ENTERPRISE"
  file_shares {
    name        = "share"
    capacity_gb = 1280
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
}

# 3,000 IOPS for each of 1.5 TiB make 4,500, which Google rounds to 5,000.
resource "google_filestore_instance" "tuned" {
  name     = "tuned"
  location = "europe-west3"
  tier     = "REGIONAL"
  file_shares {
    name        = "share"
    capacity_gb = 1536
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
  performance_config {
    iops_per_tb {
      max_iops_per_tb = 3000
    }
  }
}

resource "google_filestore_instance" "fixed" {
  name     = "fixed"
  location = "europe-west3-a"
  tier     = "ZONAL"
  file_shares {
    name        = "share"
    capacity_gb = 1200
  }
  networks {
    network = "default"
    modes   = ["MODE_IPV4"]
  }
  performance_config {
    fixed_iops {
      max_iops = 9000
    }
  }
}

resource "google_filestore_backup" "home" {
  name              = "home"
  location          = "europe-west3"
  source_instance   = google_filestore_instance.home.id
  source_file_share = "share"
}

resource "google_filestore_snapshot" "tuned" {
  name     = "tuned"
  location = "europe-west3"
  instance = google_filestore_instance.tuned.name
}

# 4 GiB is the most a node has at the lower price of memory.
resource "google_memcache_instance" "small" {
  name       = "small"
  region     = "europe-west3"
  node_count = 3
  node_config {
    cpu_count      = 2
    memory_size_mb = 4096
  }
}

resource "google_memcache_instance" "large" {
  name       = "large"
  region     = "europe-west3"
  node_count = 4
  node_config {
    cpu_count      = 4
    memory_size_mb = 25600
  }
}

resource "google_memcache_instance" "odd" {
  name       = "odd"
  region     = "me-west1"
  node_count = 2
  node_config {
    cpu_count      = 1
    memory_size_mb = 5000
  }
}
