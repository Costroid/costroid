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
  alias                       = "virginia"
  region                      = "us-east-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

# A module hands on the class and the architecture this call leaves out, and
# names its launch template through a local value.
module "shop" {
  source    = "./service"
  name      = "shop"
  instances = 2
}

# A class that comes from a resource stays not known.
resource "terraform_data" "class" {
  input = "STANDARD"
}

module "told_later" {
  source          = "./service"
  name            = "told-later"
  log_group_class = terraform_data.class.output
}

module "network" {
  source = "./network"
  zones  = ["eu-central-1a", "eu-central-1b", "eu-central-1c"]
}

# The zones are read through the module's output.
resource "aws_vpc_endpoint" "every_zone" {
  vpc_id            = "vpc-00000000000000000"
  service_name      = "com.amazonaws.eu-central-1.ecr.api"
  vpc_endpoint_type = "Interface"
  subnet_ids        = module.network.private_subnets
}

resource "aws_vpc_endpoint" "one_zone" {
  vpc_id            = "vpc-00000000000000000"
  service_name      = "com.amazonaws.eu-central-1.ecr.dkr"
  vpc_endpoint_type = "Interface"
  subnet_ids        = [module.network.private_subnets[0]]
}

# AWS lists the ingestion of us-east-1 twice at one price here, and the
# storage twice at two.
resource "aws_cloudwatch_log_group" "virginia" {
  provider = aws.virginia
  name     = "virginia"
}
