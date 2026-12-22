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
provider "aws" {
  alias                       = "us"
  region                      = "us-east-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

# Its clients are where its endpoints run, in Europe.
resource "aws_globalaccelerator_accelerator" "api" {
  name            = "api"
  ip_address_type = "DUAL_STACK"
}

resource "aws_globalaccelerator_listener" "api" {
  accelerator_arn = aws_globalaccelerator_accelerator.api.id
  protocol        = "TCP"

  port_range {
    from_port = 443
    to_port   = 443
  }
}

resource "aws_globalaccelerator_endpoint_group" "api" {
  listener_arn = aws_globalaccelerator_listener.api.id
}

# Turned off, and billed all the same.
resource "aws_globalaccelerator_accelerator" "standby" {
  name    = "standby"
  enabled = false
}

# One of its two addresses is the customer's own.
resource "aws_globalaccelerator_accelerator" "partners" {
  name         = "partners"
  ip_addresses = ["203.0.113.10"]
}

# Both are.
resource "aws_globalaccelerator_accelerator" "own" {
  name         = "own"
  ip_addresses = ["203.0.113.20", "198.51.100.20"]
}

# Players in Asia reach servers in the United States.
resource "aws_globalaccelerator_custom_routing_accelerator" "games" {
  provider = aws.us
  name     = "games"
}
