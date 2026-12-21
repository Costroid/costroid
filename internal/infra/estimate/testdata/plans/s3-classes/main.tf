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

# One bucket for each class besides S3 Standard, each with a lifecycle rule:
# the usage file states what the class holds, so the rule is accounted for.
resource "aws_s3_bucket" "class" {
  for_each = toset(["standard-ia", "one-zone-ia", "frequent", "infrequent", "archive-instant", "glacier-instant", "glacier-flexible"])
  bucket   = "example-${each.key}"

  lifecycle_rule {
    enabled = true

    transition {
      days          = 30
      storage_class = "STANDARD_IA"
    }
  }
}
