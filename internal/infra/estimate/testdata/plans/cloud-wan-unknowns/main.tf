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

# Its output is not known until the apply, and neither is what hangs on it.
resource "terraform_data" "late" {
  input = "late"
}

resource "aws_networkmanager_global_network" "main" {}

resource "aws_networkmanager_core_network" "late" {
  global_network_id  = aws_networkmanager_global_network.main.id
  create_base_policy = terraform_data.late.output == "x"
}

resource "aws_networkmanager_core_network" "regions" {
  global_network_id   = aws_networkmanager_global_network.main.id
  create_base_policy  = true
  base_policy_regions = toset([terraform_data.late.output])
}

resource "aws_networkmanager_core_network" "document" {
  global_network_id    = aws_networkmanager_global_network.main.id
  create_base_policy   = true
  base_policy_document = terraform_data.late.output
}

resource "aws_networkmanager_core_network" "main" {
  global_network_id = aws_networkmanager_global_network.main.id
}

# The policy names a VPC attachment of the same plan, so all of it waits.
resource "aws_networkmanager_core_network_policy_attachment" "main" {
  core_network_id = aws_networkmanager_core_network.main.id
  policy_document = terraform_data.late.output
}

resource "aws_networkmanager_vpc_attachment" "late" {
  core_network_id = aws_networkmanager_core_network.main.id
  vpc_arn         = terraform_data.late.output
  subnet_arns     = [terraform_data.late.output]
}
