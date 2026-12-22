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

# The class of the free tier, at its list price. Its 50 GB are in the price.
resource "aws_dms_replication_instance" "small" {
  replication_instance_id    = "small"
  replication_instance_class = "dms.t3.micro"
  allocated_storage          = 50
}

# Storage past the 50 GB of a T3 instance.
resource "aws_dms_replication_instance" "burst" {
  replication_instance_id    = "burst"
  replication_instance_class = "dms.t3.medium"
  allocated_storage          = 80
}

# In two zones, with storage past the 100 GB of an R5 instance.
resource "aws_dms_replication_instance" "pair" {
  replication_instance_id    = "pair"
  replication_instance_class = "dms.r5.xlarge"
  allocated_storage          = 250
  multi_az                   = true
}
