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

resource "terraform_data" "subnets" {
  input = "subnet-00000000000000001"
}

# The plan does not tell how many zones, and the usage file does.
resource "aws_vpc_endpoint" "told" {
  vpc_id            = "vpc-00000000000000000"
  service_name      = "com.amazonaws.eu-central-1.logs"
  vpc_endpoint_type = "Interface"
  subnet_ids        = split(",", terraform_data.subnets.output)
}

resource "aws_vpc_endpoint" "not_told" {
  vpc_id            = "vpc-00000000000000000"
  service_name      = "com.amazonaws.eu-central-1.logs"
  vpc_endpoint_type = "Interface"
  subnet_ids        = split(",", terraform_data.subnets.output)
}

# Istanbul's price list sells no endpoint.
resource "aws_subnet" "istanbul" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.9.0/24"
  availability_zone = "eu-central-1-ist-1a"
}

resource "aws_vpc_endpoint" "istanbul" {
  vpc_id            = "vpc-00000000000000000"
  service_name      = "com.amazonaws.eu-central-1.logs"
  vpc_endpoint_type = "Interface"
  subnet_ids        = [aws_subnet.istanbul.id]
}

resource "aws_vpc_endpoint" "abroad" {
  vpc_id            = "vpc-00000000000000000"
  service_name      = "com.amazonaws.vpce.eu-west-1.vpce-svc-00000000000000000"
  service_region    = "eu-west-1"
  vpc_endpoint_type = "Interface"
  subnet_ids        = ["subnet-00000000000000001"]
}

resource "aws_vpc_endpoint" "database" {
  vpc_id                     = "vpc-00000000000000000"
  resource_configuration_arn = "arn:aws:vpc-lattice:eu-central-1:000000000000:resourceconfiguration/rcfg-00000000000000000"
  vpc_endpoint_type          = "Resource"
  subnet_ids                 = ["subnet-00000000000000001"]
}

resource "aws_vpc_endpoint" "network" {
  vpc_id              = "vpc-00000000000000000"
  service_network_arn = "arn:aws:vpc-lattice:eu-central-1:000000000000:servicenetwork/sn-00000000000000000"
  vpc_endpoint_type   = "ServiceNetwork"
  subnet_ids          = ["subnet-00000000000000001"]
}
