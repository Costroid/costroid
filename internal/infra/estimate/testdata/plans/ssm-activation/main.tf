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

resource "aws_ssm_activation" "warehouse" {
  name               = "warehouse"
  iam_role           = "invented"
  registration_limit = 40
}

resource "aws_ssm_activation" "quiet" {
  name     = "quiet"
  iam_role = "invented"
}
