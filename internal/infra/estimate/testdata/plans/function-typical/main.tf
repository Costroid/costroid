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

resource "aws_cloudfront_function" "headers" {
  name    = "headers"
  runtime = "cloudfront-js-2.0"
  code    = "function handler(event) { return event.response; }"
}

resource "aws_cloudfront_function" "routes" {
  name                         = "routes"
  runtime                      = "cloudfront-js-2.0"
  code                         = "function handler(event) { return event.request; }"
  key_value_store_associations = ["arn:aws:cloudfront::000000000000:key-value-store/00000000-0000-0000-0000-000000000001"]
}
