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

# One node.
resource "aws_redshift_cluster" "small" {
  cluster_identifier  = "small"
  node_type           = "dc2.large"
  master_username     = "analyst"
  master_password     = "Invented-1"
  skip_final_snapshot = true
}

# Two nodes in each of two zones, with managed storage.
resource "aws_redshift_cluster" "main" {
  cluster_identifier                   = "main"
  node_type                            = "ra3.xlplus"
  cluster_type                         = "multi-node"
  number_of_nodes                      = 2
  multi_az                             = true
  availability_zone_relocation_enabled = false
  master_username                      = "analyst"
  master_password                      = "Invented-1"
  skip_final_snapshot                  = true
}

# RG nodes, whose snapshots have a price of their own.
resource "aws_redshift_cluster" "graviton" {
  cluster_identifier  = "graviton"
  node_type           = "rg.xlarge"
  number_of_nodes     = 3
  cluster_type        = "multi-node"
  master_username     = "analyst"
  master_password     = "Invented-1"
  skip_final_snapshot = true
}

# Two nodes and no cluster type, with snapshots in all three price tiers.
resource "aws_redshift_cluster" "archive" {
  cluster_identifier  = "archive"
  node_type           = "ra3.xlplus"
  number_of_nodes     = 2
  master_username     = "analyst"
  master_password     = "Invented-1"
  skip_final_snapshot = true
}

resource "aws_redshiftserverless_namespace" "adhoc" {
  namespace_name = "adhoc"
}

resource "aws_redshiftserverless_workgroup" "adhoc" {
  namespace_name = aws_redshiftserverless_namespace.adhoc.namespace_name
  workgroup_name = "adhoc"
  base_capacity  = 32
}
