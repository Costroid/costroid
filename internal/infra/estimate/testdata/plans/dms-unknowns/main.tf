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

resource "terraform_data" "zones" {
  input = true
}

resource "terraform_data" "size" {
  input = 300
}

# AWS's page does not say how much storage a C6i instance includes.
resource "aws_dms_replication_instance" "newer" {
  replication_instance_id    = "newer"
  replication_instance_class = "dms.c6i.large"
  allocated_storage          = 200
}

# The zones and the storage are not known until apply.
resource "aws_dms_replication_instance" "later" {
  replication_instance_id    = "later"
  replication_instance_class = "dms.t3.medium"
  allocated_storage          = terraform_data.size.output
  multi_az                   = terraform_data.zones.output
}

# No storage stated.
resource "aws_dms_replication_instance" "plain" {
  replication_instance_id    = "plain"
  replication_instance_class = "dms.r5.xlarge"
}
