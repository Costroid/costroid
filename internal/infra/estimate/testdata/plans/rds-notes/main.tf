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

# Each resource here has a part the estimate names and does not price.

# An Aurora instance is a resource of another type.
resource "aws_db_instance" "aurora" {
  engine              = "aurora-postgresql"
  engine_version      = "17.4"
  instance_class      = "db.r7g.large"
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_db_instance" "container" {
  engine              = "oracle-se2-cdb"
  license_model       = "bring-your-own-license"
  instance_class      = "db.m5.large"
  allocated_storage   = 100
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# Of Db2, the price list holds the prices of a licence of your own alone.
resource "aws_db_instance" "licence" {
  engine              = "db2-se"
  license_model       = "license-included"
  instance_class      = "db.m6i.large"
  allocated_storage   = 100
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# Its Extended Support ends with March 2027.
resource "aws_db_instance" "ending" {
  engine              = "postgres"
  engine_version      = "11.22"
  instance_class      = "db.m7g.large"
  storage_type        = "gp3"
  allocated_storage   = 20
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_db_instance" "insights" {
  engine                                = "postgres"
  engine_version                        = "17.4"
  instance_class                        = "db.m7g.large"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  database_insights_mode                = "advanced"
  performance_insights_enabled          = true
  performance_insights_retention_period = 465
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true

  blue_green_update {
    enabled = true
  }
}

# An instance of a Multi-AZ DB cluster.
resource "aws_rds_cluster_instance" "member" {
  cluster_identifier = "example"
  engine             = "postgres"
  engine_version     = "17.4"
  instance_class     = "db.m6gd.large"
}

resource "aws_rds_cluster" "old" {
  cluster_identifier  = "old"
  engine              = "aurora-postgresql"
  engine_version      = "13.18"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true

  serverlessv2_scaling_configuration {
    min_capacity = 1
    max_capacity = 4
  }
}

# Version 13 has been in Extended Support since March 2026.
resource "aws_rds_cluster_instance" "old" {
  cluster_identifier = aws_rds_cluster.old.id
  engine             = "aurora-postgresql"
  engine_version     = "13.18"
  instance_class     = "db.serverless"
}

resource "aws_rds_cluster" "first" {
  cluster_identifier  = "first"
  engine              = "aurora-mysql"
  engine_version      = "5.6.mysql_aurora.1.23.4"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

# Version 1 is older than the table of support dates. It keeps 93 days of
# Performance Insights.
resource "aws_rds_cluster_instance" "first" {
  cluster_identifier                    = aws_rds_cluster.first.id
  engine                                = "aurora-mysql"
  engine_version                        = "5.6.mysql_aurora.1.23.4"
  instance_class                        = "db.r7g.large"
  performance_insights_enabled          = true
  performance_insights_retention_period = 93
}
