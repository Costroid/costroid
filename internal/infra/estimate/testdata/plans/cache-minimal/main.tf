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

resource "aws_elasticache_replication_group" "sessions" {
  replication_group_id = "sessions"
  description          = "Sessions"
  node_type            = "cache.t4g.small"
}

resource "aws_elasticache_cluster" "pages" {
  cluster_id      = "pages"
  engine          = "memcached"
  node_type       = "cache.t4g.micro"
  num_cache_nodes = 1
}

resource "aws_elasticache_serverless_cache" "carts" {
  name   = "carts"
  engine = "valkey"

  snapshot_retention_limit = 1
}

resource "aws_memorydb_cluster" "ledger" {
  name      = "ledger"
  acl_name  = "open-access"
  node_type = "db.t4g.small"

  # The snapshots of one day are free.
  snapshot_retention_limit = 1
}

resource "aws_dax_cluster" "orders" {
  cluster_name       = "orders"
  iam_role_arn       = "arn:aws:iam::000000000000:role/dax"
  node_type          = "dax.t3.small"
  replication_factor = 1
}
