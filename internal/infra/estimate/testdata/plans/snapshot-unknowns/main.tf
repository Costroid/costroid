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

# An Outpost's snapshots have a price of their own.
resource "aws_ebs_snapshot" "outpost" {
  volume_id   = "vol-00000000000000000"
  outpost_arn = "arn:aws:outposts:eu-central-1:000000000000:outpost/op-00000000000000000"
}

# Archived, with no usage: both of its prices are named.
resource "aws_ebs_snapshot" "archived" {
  volume_id    = "vol-00000000000000000"
  storage_tier = "archive"
}

resource "aws_ebs_snapshot_copy" "abroad" {
  source_snapshot_id          = "snap-00000000000000000"
  source_region               = "eu-west-1"
  completion_duration_minutes = 60
}

# The tier is not known until apply, so no tier's price is taken.
resource "terraform_data" "tier" {
  input = "standard"
}

resource "aws_ebs_snapshot" "later" {
  volume_id    = "vol-00000000000000000"
  storage_tier = terraform_data.tier.output
}
