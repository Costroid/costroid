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

resource "aws_subnet" "istanbul" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.64.0/24"
  availability_zone = "eu-central-1-ist-1a"
}

resource "aws_db_subnet_group" "istanbul" {
  name       = "istanbul"
  subnet_ids = [aws_subnet.istanbul.id]
}

# PostgreSQL 13 in Istanbul, through its subnet group, in Extended Support.
resource "aws_db_instance" "local" {
  engine               = "postgres"
  engine_version       = "13.20"
  instance_class       = "db.m7i.large"
  multi_az             = false
  storage_type         = "gp3"
  allocated_storage    = 100
  db_subnet_group_name = aws_db_subnet_group.istanbul.name
  username             = "app"
  password             = "invented-password"
  skip_final_snapshot  = true
}

# The price list cuts this class's usage type short in Istanbul too.
resource "aws_db_instance" "large" {
  engine              = "postgres"
  engine_version      = "16.6"
  instance_class      = "db.m7i.2xlarge"
  multi_az            = false
  availability_zone   = "eu-central-1-ist-1a"
  storage_type        = "gp3"
  allocated_storage   = 100
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# Istanbul sells no Multi-AZ instance, no io2 and no Aurora.
resource "aws_db_instance" "standby" {
  engine               = "postgres"
  engine_version       = "16.6"
  instance_class       = "db.m7i.large"
  multi_az             = true
  storage_type         = "io2"
  allocated_storage    = 100
  iops                 = 3000
  db_subnet_group_name = aws_db_subnet_group.istanbul.name
  username             = "app"
  password             = "invented-password"
  skip_final_snapshot  = true
}

resource "aws_rds_cluster" "aurora" {
  engine               = "aurora-postgresql"
  engine_version       = "16.6"
  db_subnet_group_name = aws_db_subnet_group.istanbul.name
  master_username      = "app"
  master_password      = "invented-password"
  skip_final_snapshot  = true
}

resource "aws_rds_cluster_instance" "aurora" {
  cluster_identifier = aws_rds_cluster.aurora.id
  engine             = aws_rds_cluster.aurora.engine
  instance_class     = "db.r7g.large"
  availability_zone  = "eu-central-1-ist-1a"
}

# No zone of its own: the instance is in its cluster's subnet group, in
# Istanbul, so it is left out there too.
resource "aws_rds_cluster_instance" "aurora_reader" {
  cluster_identifier = aws_rds_cluster.aurora.id
  engine             = aws_rds_cluster.aurora.engine
  instance_class     = "db.r7g.large"
}
