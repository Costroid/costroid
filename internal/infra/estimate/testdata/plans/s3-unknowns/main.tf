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

resource "terraform_data" "region" {
  input = "eu-central-1"
}

# A lifecycle rule can move this bucket's objects to a cheaper class, and
# the usage file does not say how much it moves.
resource "aws_s3_bucket" "cooling" {
  bucket = "example-cooling"
}

resource "aws_s3_bucket_lifecycle_configuration" "cooling" {
  bucket = aws_s3_bucket.cooling.id

  rule {
    id     = "cool"
    status = "Enabled"

    filter {}

    transition {
      days          = 30
      storage_class = "STANDARD_IA"
    }
  }
}

# The same rule in the bucket's own block.
resource "aws_s3_bucket" "inline" {
  bucket = "example-inline"

  lifecycle_rule {
    enabled = true

    transition {
      days          = 90
      storage_class = "GLACIER"
    }
  }
}

# The plan does not know which bucket this rule is for, so it may be any.
resource "aws_s3_bucket_lifecycle_configuration" "unknown" {
  bucket = "example-${terraform_data.region.id}"

  rule {
    id     = "cool"
    status = "Enabled"

    filter {}

    transition {
      days          = 30
      storage_class = "STANDARD_IA"
    }
  }
}

resource "aws_s3_bucket" "apart" {
  bucket = "example-apart"
}
