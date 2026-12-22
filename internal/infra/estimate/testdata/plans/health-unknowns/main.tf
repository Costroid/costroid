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

resource "terraform_data" "interval" {
  input = 10
}

resource "terraform_data" "type" {
  input = "HTTPS"
}

# The plan does not know how often it checks.
resource "aws_route53_health_check" "interval" {
  fqdn             = "www.example.com"
  port             = 80
  type             = "HTTP"
  request_interval = terraform_data.interval.output
}

# The plan does not know what it checks with.
resource "aws_route53_health_check" "type" {
  fqdn = "www.example.com"
  port = 443
  type = terraform_data.type.output
}
