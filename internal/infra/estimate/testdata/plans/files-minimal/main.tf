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

resource "aws_efs_file_system" "shared" {
  creation_token = "shared"
}

resource "aws_fsx_windows_file_system" "office" {
  subnet_ids          = ["subnet-0a"]
  storage_capacity    = 300
  throughput_capacity = 32

  self_managed_active_directory {
    domain_name = "corp.example.com"
    dns_ips     = ["10.0.0.10"]
    username    = "joiner"
    password    = "invented"
  }
}

resource "aws_fsx_ontap_file_system" "volumes" {
  subnet_ids          = ["subnet-0a"]
  storage_capacity    = 1024
  throughput_capacity = 128
  deployment_type     = "SINGLE_AZ_1"
  preferred_subnet_id = "subnet-0a"
}

resource "aws_fsx_openzfs_file_system" "builds" {
  subnet_ids          = ["subnet-0a"]
  storage_capacity    = 64
  throughput_capacity = 64
  deployment_type     = "SINGLE_AZ_1"
}

resource "aws_fsx_lustre_file_system" "scratch" {
  subnet_ids       = ["subnet-0a"]
  storage_capacity = 1200
}
