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

resource "terraform_data" "later" {
  input = "elastic"
}

resource "aws_efs_file_system" "mode" {
  creation_token  = "mode"
  throughput_mode = terraform_data.later.output
}

# The throughput its storage includes is not taken off without storage_gb.
resource "aws_efs_file_system" "builds" {
  creation_token                  = "builds"
  throughput_mode                 = "provisioned"
  provisioned_throughput_in_mibps = 20
}

resource "aws_efs_file_system" "tiers" {
  creation_token  = "tiers"
  throughput_mode = "elastic"

  lifecycle_policy {
    transition_to_archive = "AFTER_90_DAYS"
  }
}

resource "aws_fsx_openzfs_file_system" "cache" {
  subnet_ids          = ["subnet-0a", "subnet-0b"]
  preferred_subnet_id = "subnet-0a"
  storage_type        = "INTELLIGENT_TIERING"
  throughput_capacity = 320
  deployment_type     = "MULTI_AZ_1"

  read_cache_configuration {
    sizing_mode = "PROPORTIONAL_TO_THROUGHPUT_CAPACITY"
  }
}

resource "aws_fsx_lustre_file_system" "cache" {
  subnet_ids          = ["subnet-0a"]
  deployment_type     = "PERSISTENT_2"
  storage_type        = "INTELLIGENT_TIERING"
  throughput_capacity = 4000

  metadata_configuration {
    mode = "USER_PROVISIONED"
    iops = 12000
  }

  data_read_cache_configuration {
    sizing_mode = "PROPORTIONAL_TO_THROUGHPUT_CAPACITY"
  }
}

resource "aws_fsx_lustre_file_system" "restored" {
  subnet_ids                  = ["subnet-0a"]
  deployment_type             = "PERSISTENT_2"
  backup_id                   = "backup-0123456789abcdef0"
  per_unit_storage_throughput = 125
}
