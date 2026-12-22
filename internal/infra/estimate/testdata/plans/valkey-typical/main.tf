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
  instance_id   = "main-cache"
  location      = "europe-west3"
  node_type     = "HIGHMEM_MEDIUM"
  shard_count   = 3
  replica_count = 1
  persistence_config {
    mode = "AOF"
    aof_config {
      append_fsync = "EVERY_SEC"
    }
  }
  automated_backup_config {
    retention = "604800s"
    fixed_frequency_schedule {
      start_time {
        hours = 3
      }
    }
  }
}

# No replicas and no mode are named.
resource "google_memorystore_instance" "small" {
  instance_id = "small-cache"
  location    = "europe-west3"
  node_type   = "STANDARD_SMALL"
  shard_count = 2
  mode        = "CLUSTER"
}

# Snapshots, which cost nothing, and no usage for its backups.
resource "google_memorystore_instance" "snapshots" {
  instance_id = "snapshots-cache"
  location    = "europe-west3"
  node_type   = "CUSTOM_MINI"
  shard_count = 1
  mode        = "CLUSTER_DISABLED"
  persistence_config {
    mode = "RDB"
    rdb_config {
      rdb_snapshot_period = "TWELVE_HOURS"
    }
  }
  automated_backup_config {
    retention = "604800s"
    fixed_frequency_schedule {
      start_time {
        hours = 3
      }
    }
  }
}

resource "google_memorystore_instance" "brazil" {
  instance_id = "brazil-cache"
  location    = "southamerica-east1"
  node_type   = "STANDARD_SMALL"
  shard_count = 1
}

resource "google_redis_cluster" "orders" {
  name          = "orders-cluster"
  shard_count   = 3
  replica_count = 2
  persistence_config {
    mode = "AOF"
    aof_config {
      append_fsync = "EVERYSEC"
    }
  }
  psc_configs {
    network = "projects/costroid-example/global/networks/default"
  }
}

resource "google_redis_cluster" "sessions" {
  name        = "sessions-cluster"
  shard_count = 5
  node_type   = "REDIS_HIGHMEM_XLARGE"
  automated_backup_config {
    retention = "604800s"
    fixed_frequency_schedule {
      start_time {
        hours = 3
      }
    }
  }
  psc_configs {
    network = "projects/costroid-example/global/networks/default"
  }
}
