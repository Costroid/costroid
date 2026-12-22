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

# Three shards with two replicas each, which is nine nodes.
resource "aws_memorydb_cluster" "ledger" {
  name                     = "ledger"
  acl_name                 = "open-access"
  engine                   = "valkey"
  node_type                = "db.r7g.large"
  num_shards               = 3
  num_replicas_per_shard   = 2
  snapshot_retention_limit = 7
}

resource "aws_memorydb_cluster" "sessions" {
  name                   = "sessions"
  acl_name               = "open-access"
  engine                 = "redis"
  node_type              = "db.r6gd.xlarge"
  num_replicas_per_shard = 0
  data_tiering           = true
}

# Its writes are copied to another Region.
resource "aws_memorydb_cluster" "profiles" {
  name                      = "profiles"
  acl_name                  = "open-access"
  engine                    = "valkey"
  node_type                 = "db.r7g.xlarge"
  multi_region_cluster_name = "example-profiles"
  snapshot_retention_limit  = 2
}

resource "aws_dax_cluster" "orders" {
  cluster_name       = "orders"
  iam_role_arn       = "arn:aws:iam::000000000000:role/dax"
  node_type          = "dax.r5.large"
  replication_factor = 3
}
