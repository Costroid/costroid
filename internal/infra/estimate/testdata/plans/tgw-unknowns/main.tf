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

# The transit gateway is another account's, and the VPC is not known until
# apply. The attachment costs the same.
resource "terraform_data" "vpc" {
  input = "vpc-00000000000000000"
}

resource "aws_ec2_transit_gateway_vpc_attachment" "shared" {
  transit_gateway_id = "tgw-00000000000000000"
  vpc_id             = terraform_data.vpc.output
  subnet_ids         = [terraform_data.vpc.id]
}

# A second provider, in a Region whose price list the bundle holds with no
# transit gateway.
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

resource "aws_ec2_transit_gateway_vpc_attachment" "virginia" {
  provider           = aws.virginia
  transit_gateway_id = "tgw-00000000000000001"
  vpc_id             = "vpc-00000000000000001"
  subnet_ids         = ["subnet-00000000000000001"]
}
