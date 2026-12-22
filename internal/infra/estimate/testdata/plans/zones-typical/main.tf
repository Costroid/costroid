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
resource "aws_db_instance" "orders" {
  identifier          = "orders"
  engine              = "postgres"
  engine_version      = "17.4"
  instance_class      = "db.m7g.large"
  allocated_storage   = 100
  storage_type        = "gp3"
  multi_az            = true
  username            = "orders"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster" "events" {
  cluster_identifier  = "events"
  engine              = "aurora-postgresql"
  engine_version      = "17.4"
  master_username     = "events"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_elasticache_cluster" "sessions" {
  cluster_id      = "sessions"
  engine          = "memcached"
  node_type       = "cache.t4g.small"
  num_cache_nodes = 2
}

resource "aws_elasticache_replication_group" "carts" {
  replication_group_id = "carts"
  description          = "Carts"
  engine               = "valkey"
  node_type            = "cache.t4g.small"
  num_cache_clusters   = 2
}

resource "aws_msk_cluster" "clicks" {
  cluster_name           = "clicks"
  kafka_version          = "3.9.x"
  number_of_broker_nodes = 3

  broker_node_group_info {
    instance_type   = "kafka.t3.small"
    client_subnets  = ["subnet-0000000000000000a", "subnet-0000000000000000b", "subnet-0000000000000000c"]
    security_groups = ["sg-00000000000000000"]

    storage_info {
      ebs_storage_info {
        volume_size = 100
      }
    }
  }
}
