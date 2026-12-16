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

# The cluster is named by a literal identifier, so the plan does not tell
# which cluster it is or how that cluster stores its data.
resource "aws_rds_cluster_instance" "orphan" {
  cluster_identifier = "made-elsewhere"
  engine             = "aurora-postgresql"
  instance_class     = "db.r7g.large"
}

# The cluster does not set its storage type, so the plan does not know it.
resource "aws_rds_cluster" "plain" {
  engine              = "aurora-postgresql"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster_instance" "plain" {
  cluster_identifier = aws_rds_cluster.plain.id
  engine             = aws_rds_cluster.plain.engine
  instance_class     = "db.r7g.large"
}

resource "aws_rds_cluster" "rewind" {
  engine               = "aurora-mysql"
  engine_version       = "8.0.mysql_aurora.3.08.0"
  backtrack_window     = 3600
  enable_http_endpoint = true
  master_username      = "app"
  master_password      = "invented-password"
  skip_final_snapshot  = true
}

resource "aws_rds_cluster" "classic" {
  engine              = "aurora-mysql"
  engine_mode         = "serverless"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster" "sharded" {
  engine                   = "aurora-postgresql"
  engine_version           = "16.6"
  cluster_scalability_type = "limitless"
  storage_type             = "aurora-iopt1"
  master_username          = "app"
  master_password          = "invented-password"
  skip_final_snapshot      = true
}

# A Multi-AZ DB cluster on gp3 with IOPS set, of a version the table of
# support dates does not hold.
resource "aws_rds_cluster" "metrics" {
  engine                    = "postgres"
  engine_version            = "10.23"
  db_cluster_instance_class = "db.m6gd.large"
  storage_type              = "gp3"
  allocated_storage         = 400
  iops                      = 12000
  master_username           = "app"
  master_password           = "invented-password"
  skip_final_snapshot       = true
}
