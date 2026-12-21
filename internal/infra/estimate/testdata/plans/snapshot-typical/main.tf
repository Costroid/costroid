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

resource "aws_ebs_snapshot" "daily" {
  volume_id = "vol-00000000000000000"
}

resource "aws_ebs_snapshot" "yearly" {
  volume_id    = "vol-00000000000000000"
  storage_tier = "archive"
}

resource "aws_ebs_snapshot_copy" "nearby" {
  source_snapshot_id = aws_ebs_snapshot.daily.id
  source_region      = "eu-central-1"
}

resource "aws_ebs_snapshot_copy" "yearly" {
  source_snapshot_id = aws_ebs_snapshot.yearly.id
  source_region      = "eu-central-1"
  storage_tier       = "archive"
}
