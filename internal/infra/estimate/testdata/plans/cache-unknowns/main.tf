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

resource "terraform_data" "choices" {
  input = {
    engine         = "redis"
    engine_version = "7.1"
    node_type      = "cache.m6g.large"
    durability     = "sync"
    minimum        = 5
    shards         = 2
    nodes          = 3
  }
}

# The plan states neither its engine nor a count of nodes.
resource "aws_elasticache_replication_group" "bare" {
  replication_group_id = "bare"
  description          = "No engine and no count"
  node_type            = "cache.m6g.large"
}

resource "aws_elasticache_replication_group" "shards" {
  replication_group_id       = "shards"
  description                = "Shards without a count of replicas"
  engine                     = "valkey"
  engine_version             = "8.1"
  node_type                  = "cache.m7g.large"
  num_node_groups            = 3
  automatic_failover_enabled = true
}

resource "aws_elasticache_replication_group" "version" {
  replication_group_id = "version"
  description          = "Version known after apply"
  engine               = "redis"
  engine_version       = terraform_data.choices.output.engine_version
  node_type            = "cache.m6g.large"
  num_cache_clusters   = 2
}

resource "aws_elasticache_replication_group" "size" {
  replication_group_id = "size"
  description          = "Node type known after apply"
  engine               = "redis"
  engine_version       = "7.1"
  node_type            = terraform_data.choices.output.node_type
  num_cache_clusters   = 2
}

resource "aws_elasticache_replication_group" "durability" {
  replication_group_id       = "durability"
  description                = "Durability known after apply"
  engine                     = "valkey"
  engine_version             = "9.0"
  node_type                  = "cache.m7g.large"
  num_cache_clusters         = 2
  transit_encryption_enabled = true
  durability                 = terraform_data.choices.output.durability
}

resource "aws_elasticache_replication_group" "count" {
  replication_group_id = "count"
  description          = "Count known after apply, stated by the usage file"
  engine               = terraform_data.choices.output.engine
  node_type            = "cache.m6g.large"
  num_node_groups      = terraform_data.choices.output.shards
}

# Three more nodes: in a group of an unknown version, in one the plan does not
# hold, and in one of an unknown engine.
resource "aws_elasticache_cluster" "version_reader" {
  cluster_id           = "version-reader"
  replication_group_id = aws_elasticache_replication_group.version.id
}

resource "aws_elasticache_cluster" "elsewhere" {
  cluster_id           = "elsewhere"
  replication_group_id = "another-stack"
}

resource "aws_elasticache_cluster" "bare_reader" {
  cluster_id           = "bare-reader"
  replication_group_id = aws_elasticache_replication_group.bare.id
}

resource "aws_elasticache_cluster" "single" {
  cluster_id     = "single"
  engine         = "redis"
  engine_version = terraform_data.choices.output.engine_version
  node_type      = "cache.m5.large"
}

resource "aws_elasticache_cluster" "pages" {
  cluster_id      = "pages"
  engine          = "memcached"
  node_type       = "cache.m7g.large"
  num_cache_nodes = terraform_data.choices.output.nodes
}

# The plan cannot tell the least it pays for.
resource "aws_elasticache_serverless_cache" "minimum" {
  name   = "minimum"
  engine = "redis"

  cache_usage_limits {
    data_storage {
      minimum = terraform_data.choices.output.minimum
      unit    = "GB"
    }
  }
}

resource "aws_memorydb_cluster" "engine" {
  name       = "engine"
  acl_name   = "open-access"
  node_type  = "db.r7g.large"
  num_shards = 2
}
