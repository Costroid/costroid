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

# Aurora MySQL 2 on Standard storage, in year 3 of Extended Support.
resource "aws_rds_cluster" "forum" {
  engine              = "aurora-mysql"
  engine_version      = "5.7.mysql_aurora.2.12.4"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster_instance" "forum" {
  cluster_identifier = aws_rds_cluster.forum.id
  engine             = aws_rds_cluster.forum.engine
  instance_class     = "db.r7g.large"
}

# Aurora MySQL 3 on I/O-Optimized storage, which AWS sells from 3.03.1,
# with a provisioned writer and a Serverless v2 reader.
resource "aws_rds_cluster" "shop" {
  engine              = "aurora-mysql"
  engine_version      = "8.0.mysql_aurora.3.08.0"
  storage_type        = "aurora-iopt1"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
  serverlessv2_scaling_configuration {
    min_capacity = 0.5
    max_capacity = 8
  }
}

resource "aws_rds_cluster_instance" "shop_writer" {
  cluster_identifier = aws_rds_cluster.shop.id
  engine             = aws_rds_cluster.shop.engine
  instance_class     = "db.r7g.large"
}

resource "aws_rds_cluster_instance" "shop_reader" {
  cluster_identifier = aws_rds_cluster.shop.id
  engine             = aws_rds_cluster.shop.engine
  instance_class     = "db.serverless"
}

# Aurora PostgreSQL 13 on Standard storage, in year 1 of Extended Support.
resource "aws_rds_cluster" "ledger" {
  engine                   = "aurora-postgresql"
  engine_version           = "13.18"
  storage_type             = "aurora"
  engine_lifecycle_support = "open-source-rds-extended-support"
  master_username          = "app"
  master_password          = "invented-password"
  skip_final_snapshot      = true
}

resource "aws_rds_cluster_instance" "ledger" {
  count              = 2
  cluster_identifier = aws_rds_cluster.ledger.id
  engine             = aws_rds_cluster.ledger.engine
  instance_class     = "db.r7g.large"
}

# A Multi-AZ DB cluster of PostgreSQL 13 on io1.
resource "aws_rds_cluster" "events" {
  engine                    = "postgres"
  engine_version            = "13.20"
  db_cluster_instance_class = "db.m6gd.large"
  storage_type              = "io1"
  allocated_storage         = 100
  iops                      = 3000
  master_username           = "app"
  master_password           = "invented-password"
  skip_final_snapshot       = true
}
