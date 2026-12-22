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

resource "aws_docdb_cluster" "app" {
  cluster_identifier  = "app"
  skip_final_snapshot = true
}

# Two instances of one class, a primary and a replica.
resource "aws_docdb_cluster_instance" "app" {
  count              = 2
  cluster_identifier = aws_docdb_cluster.app.id
  instance_class     = "db.r6g.large"
}

# A burstable instance, whose CPU credits the usage file states.
resource "aws_docdb_cluster_instance" "small" {
  cluster_identifier = aws_docdb_cluster.app.id
  instance_class     = "db.t4g.medium"
}

# I/O-Optimized storage: its instances cost more, and its I/O nothing.
resource "aws_docdb_cluster" "busy" {
  cluster_identifier  = "busy"
  storage_type        = "iopt1"
  skip_final_snapshot = true

  serverless_v2_scaling_configuration {
    min_capacity = 1
    max_capacity = 8
  }
}

resource "aws_docdb_cluster_instance" "busy" {
  cluster_identifier = aws_docdb_cluster.busy.id
  instance_class     = "db.r5.2xlarge"
}

# Serverless capacity, on I/O-Optimized and on Standard storage.
resource "aws_docdb_cluster_instance" "elastic" {
  cluster_identifier = aws_docdb_cluster.busy.id
  instance_class     = "db.serverless"
}

resource "aws_docdb_cluster_instance" "plain" {
  cluster_identifier = aws_docdb_cluster.app.id
  instance_class     = "db.serverless"
}

# Version 3.6 is in Extended Support, billed by the vCPU.
resource "aws_docdb_cluster" "old" {
  cluster_identifier  = "old"
  engine_version      = "3.6.0"
  skip_final_snapshot = true
}

resource "aws_docdb_cluster_instance" "old" {
  cluster_identifier = aws_docdb_cluster.old.id
  instance_class     = "db.r5.2xlarge"
}

resource "aws_docdb_cluster_instance" "old_small" {
  cluster_identifier = aws_docdb_cluster.old.id
  instance_class     = "db.t3.medium"
}
