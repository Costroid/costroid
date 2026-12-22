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
# Which addresses it takes is known after the apply.
resource "terraform_data" "address" {
  input = "203.0.113.10"
}

resource "aws_globalaccelerator_accelerator" "later" {
  name         = "later"
  ip_addresses = [terraform_data.address.output]
}

# AWS does not say which of its places Mexico belongs to.
resource "aws_globalaccelerator_accelerator" "mexico" {
  provider = aws.mexico
  name     = "mexico"
}

provider "aws" {
  alias                       = "mexico"
  region                      = "mx-central-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}
