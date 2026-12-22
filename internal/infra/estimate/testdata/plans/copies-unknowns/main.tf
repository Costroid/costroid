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
  input = { zones = "MULTI_AZ_1", mode = "elastic", region = "us-east-1" }
}

resource "aws_efs_file_system" "later" {
  creation_token  = "later"
  throughput_mode = terraform_data.later.output.mode
}

# Where the replica goes, and its source's throughput mode, are known after
# the apply.
resource "aws_efs_replication_configuration" "later" {
  source_file_system_id = aws_efs_file_system.later.id

  destination {
    region = terraform_data.later.output.region
  }
}

# A backup of a file system the plan does not hold.
resource "aws_fsx_backup" "other" {
  file_system_id = "fs-0123456789abcdef0"
}

resource "aws_fsx_windows_file_system" "later" {
  active_directory_id = "d-0123456789"
  deployment_type     = terraform_data.later.output.zones
  storage_capacity    = 300
  throughput_capacity = 32
  subnet_ids          = ["subnet-0000000000000000a"]
}

resource "aws_fsx_backup" "later" {
  file_system_id = aws_fsx_windows_file_system.later.id
}
