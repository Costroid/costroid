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

resource "terraform_data" "spec" {
  input = "RSA_2048"
}

resource "terraform_data" "rotate" {
  input = true
}

# The plan does not know what kind of key it is, which its requests' price
# waits for.
resource "aws_kms_key" "kind" {
  description              = "kind"
  key_usage                = "SIGN_VERIFY"
  customer_master_key_spec = terraform_data.spec.output
}

resource "aws_kms_key" "rotated" {
  description         = "rotated"
  enable_key_rotation = terraform_data.rotate.output
}

resource "aws_kms_external_key" "kind" {
  description = "kind"
  key_usage   = "SIGN_VERIFY"
  key_spec    = terraform_data.spec.output
}
