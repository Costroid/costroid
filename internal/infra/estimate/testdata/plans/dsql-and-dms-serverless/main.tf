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

# Priced by its use, from the usage file.
resource "aws_dsql_cluster" "orders" {}

# No usage is stated.
resource "aws_dsql_cluster" "idle" {}

resource "aws_dsql_cluster_policy" "orders" {
  identifier = aws_dsql_cluster.orders.identifier
  policy     = jsonencode({ Version = "2012-10-17", Statement = [] })
}

locals {
  source = "arn:aws:dms:eu-central-1:111122223333:endpoint:SOURCE"
  target = "arn:aws:dms:eu-central-1:111122223333:endpoint:TARGET"
  tables = jsonencode({ rules = [] })
}

# It goes on after the first load, so it holds at least 4 DCUs in two zones.
resource "aws_dms_replication_config" "changes" {
  replication_config_identifier = "changes"
  replication_type              = "full-load-and-cdc"
  source_endpoint_arn           = local.source
  target_endpoint_arn           = local.target
  table_mappings                = local.tables
  start_replication             = true

  compute_config {
    replication_subnet_group_id = "dms"
    min_capacity_units          = 4
    max_capacity_units          = 16
    multi_az                    = true
  }
}

# No least capacity, so 1 DCU.
resource "aws_dms_replication_config" "small" {
  replication_config_identifier = "small"
  replication_type              = "cdc"
  source_endpoint_arn           = local.source
  target_endpoint_arn           = local.target
  table_mappings                = local.tables
  start_replication             = true

  compute_config {
    replication_subnet_group_id = "dms"
    max_capacity_units          = 8
    multi_az                    = false
  }
}

# Its hours are in the usage file.
resource "aws_dms_replication_config" "stated" {
  replication_config_identifier = "stated"
  replication_type              = "cdc"
  source_endpoint_arn           = local.source
  target_endpoint_arn           = local.target
  table_mappings                = local.tables
  start_replication             = true

  compute_config {
    replication_subnet_group_id = "dms"
    min_capacity_units          = 2
    max_capacity_units          = 8
    multi_az                    = false
  }
}

# It ends after the load, so the plan tells no hours.
resource "aws_dms_replication_config" "load" {
  replication_config_identifier = "load"
  replication_type              = "full-load"
  source_endpoint_arn           = local.source
  target_endpoint_arn           = local.target
  table_mappings                = local.tables
  start_replication             = true

  compute_config {
    replication_subnet_group_id = "dms"
    max_capacity_units          = 8
    multi_az                    = false
  }
}
