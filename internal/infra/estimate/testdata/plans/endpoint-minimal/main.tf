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

# A gateway endpoint costs nothing, and an endpoint that states no type is
# one.
resource "aws_vpc_endpoint" "s3" {
  vpc_id       = "vpc-00000000000000000"
  service_name = "com.amazonaws.eu-central-1.s3"
}

resource "aws_vpc_endpoint" "logs" {
  vpc_id            = "vpc-00000000000000000"
  service_name      = "com.amazonaws.eu-central-1.logs"
  vpc_endpoint_type = "Interface"
  subnet_ids        = ["subnet-00000000000000001", "subnet-00000000000000002"]
}
