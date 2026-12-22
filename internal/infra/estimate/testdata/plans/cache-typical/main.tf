terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "6.75.0" }
  }
}

provider "aws" {
  region                      = "eu-central-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

# Two shards with two replicas each, which is six nodes, that write each
# change before they answer.
resource "aws_elasticache_replication_group" "durable" {
  replication_group_id       = "durable"
  description                = "Orders"
  engine                     = "valkey"
  engine_version             = "9.0"
  node_type                  = "cache.r7g.large"
  num_node_groups            = 2
  replicas_per_node_group    = 2
  automatic_failover_enabled = true
  transit_encryption_enabled = true
  durability                 = "sync"
  snapshot_retention_limit   = 7
}

# Version 5 has been in Extended Support since February 2026.
resource "aws_elasticache_replication_group" "old" {
  replication_group_id       = "old"
  description                = "Older sessions"
  engine                     = "redis"
  engine_version             = "5.0.6"
  node_type                  = "cache.m6g.large"
  num_cache_clusters         = 2
  automatic_failover_enabled = true
}

# One node more in the group above, of the group's own size and version.
resource "aws_elasticache_cluster" "reader" {
  cluster_id           = "old-reader"
  replication_group_id = aws_elasticache_replication_group.old.id

  # Its group's backups hold this node's data too.
  snapshot_retention_limit = 1
}

# Data past the memory is on SSD, which the price of the node includes.
resource "aws_elasticache_replication_group" "tiered" {
  replication_group_id = "tiered"
  description          = "Catalogue"
  engine               = "redis"
  engine_version       = "7.1"
  node_type            = "cache.r6gd.xlarge"
  num_cache_clusters   = 3
  data_tiering_enabled = true
}

resource "aws_elasticache_replication_group" "six" {
  replication_group_id = "six"
  description          = "Rate limits"
  engine               = "redis"
  engine_version       = "6.x"
  node_type            = "cache.t4g.small"

  # Backups whose size the usage file does not state.
  snapshot_retention_limit = 1
}

resource "aws_elasticache_cluster" "cart_rules" {
  cluster_id               = "cart-rules"
  engine                   = "redis"
  engine_version           = "7.1"
  node_type                = "cache.t4g.small"
  num_cache_nodes          = 1
  snapshot_retention_limit = 1
}

# Older than the table of support dates.
resource "aws_elasticache_cluster" "oldest" {
  cluster_id      = "oldest"
  engine          = "redis"
  engine_version  = "3.2.10"
  node_type       = "cache.m5.large"
  num_cache_nodes = 1

  # Backups whose size the usage file does not state.
  snapshot_retention_limit = 1
}

# A node on an Outposts rack has a price of its own.
resource "aws_elasticache_cluster" "site" {
  cluster_id            = "site"
  engine                = "redis"
  engine_version        = "7.1"
  node_type             = "cache.m5.large"
  num_cache_nodes       = 1
  outpost_mode          = "single-outpost"
  preferred_outpost_arn = "arn:aws:outposts:eu-central-1:000000000000:outpost/op-00000000000000000"
}

resource "aws_elasticache_cluster" "pages" {
  cluster_id      = "pages"
  engine          = "memcached"
  node_type       = "cache.m7g.large"
  num_cache_nodes = 4
  az_mode         = "cross-az"
}

# Two shards with a replica count each, three nodes and two.
resource "aws_elasticache_replication_group" "uneven" {
  replication_group_id       = "uneven"
  description                = "Search results"
  engine                     = "valkey"
  engine_version             = "8.1"
  node_type                  = "cache.m7g.large"
  automatic_failover_enabled = true

  node_group_configuration {
    node_group_id = "0001"
    slots         = "0-8191"
    replica_count = 2
  }

  node_group_configuration {
    node_group_id = "0002"
    slots         = "8192-16383"
    replica_count = 1
  }
}

# The usage file states how many nodes it scales to.
resource "aws_elasticache_replication_group" "scaled" {
  replication_group_id       = "scaled"
  description                = "Feed"
  engine                     = "valkey"
  engine_version             = "8.1"
  node_type                  = "cache.r7g.large"
  num_node_groups            = 2
  replicas_per_node_group    = 1
  automatic_failover_enabled = true
}

# The primary of a Global Datastore.
resource "aws_elasticache_replication_group" "world" {
  replication_group_id     = "world"
  description              = "Prices"
  engine                   = "redis"
  engine_version           = "7.1"
  node_type                = "cache.m6g.large"
  num_cache_clusters       = 2
  snapshot_retention_limit = 1
}

resource "aws_elasticache_global_replication_group" "world" {
  global_replication_group_id_suffix = "world"
  primary_replication_group_id       = aws_elasticache_replication_group.world.id
}

resource "aws_elasticache_cluster" "scaled_reader" {
  cluster_id           = "scaled-reader"
  replication_group_id = aws_elasticache_replication_group.scaled.id
}

resource "aws_elasticache_global_replication_group" "feed" {
  global_replication_group_id_suffix = "feed"
  primary_replication_group_id       = aws_elasticache_replication_group.scaled.id
}

# A replica in this Region of a group in another.
resource "aws_elasticache_replication_group" "copy" {
  replication_group_id        = "copy"
  description                 = "Copy of another Region's"
  global_replication_group_id = "example-global"
  num_cache_clusters          = 2
}

resource "aws_elasticache_serverless_cache" "carts" {
  name                     = "carts"
  engine                   = "valkey"
  snapshot_retention_limit = 3
}

# It pays for the least it may use, of data and of requests.
resource "aws_elasticache_serverless_cache" "launch" {
  name   = "launch"
  engine = "redis"

  cache_usage_limits {
    data_storage {
      minimum = 10
      maximum = 100
      unit    = "GB"
    }

    ecpu_per_second {
      minimum = 2000
      maximum = 50000
    }
  }
}

resource "aws_elasticache_serverless_cache" "pages" {
  name   = "pages"
  engine = "memcached"
}
