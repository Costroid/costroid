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

# A Simple AD, large because it states no size.
resource "aws_directory_service_directory" "simple" {
  name     = "simple.example.com"
  password = "Invented-pass-1"

  vpc_settings {
    vpc_id     = "vpc-0a1b2c3d4e5f60718"
    subnet_ids = ["subnet-0a1b2c3d4e5f60718", "subnet-0f1e2d3c4b5a69788"]
  }
}

# A small Simple AD.
resource "aws_directory_service_directory" "small" {
  name     = "small.example.com"
  password = "Invented-pass-1"
  size     = "Small"

  vpc_settings {
    vpc_id     = "vpc-0a1b2c3d4e5f60718"
    subnet_ids = ["subnet-0a1b2c3d4e5f60718", "subnet-0f1e2d3c4b5a69788"]
  }
}

# A small AD Connector, at the price of a small Simple AD.
resource "aws_directory_service_directory" "connector" {
  name     = "connector.example.com"
  password = "Invented-pass-1"
  type     = "ADConnector"
  size     = "Small"

  connect_settings {
    vpc_id            = "vpc-0a1b2c3d4e5f60718"
    subnet_ids        = ["subnet-0a1b2c3d4e5f60718", "subnet-0f1e2d3c4b5a69788"]
    customer_dns_ips  = ["10.0.0.10"]
    customer_username = "invented"
  }
}

# A managed Microsoft AD, of the Enterprise edition because it states none.
resource "aws_directory_service_directory" "managed" {
  name     = "managed.example.com"
  password = "Invented-pass-1"
  type     = "MicrosoftAD"

  vpc_settings {
    vpc_id     = "vpc-0a1b2c3d4e5f60718"
    subnet_ids = ["subnet-0a1b2c3d4e5f60718", "subnet-0f1e2d3c4b5a69788"]
  }
}

# The Standard edition with four domain controllers.
resource "aws_directory_service_directory" "wide" {
  name     = "wide.example.com"
  password = "Invented-pass-1"
  type     = "MicrosoftAD"
  edition  = "Standard"

  desired_number_of_domain_controllers = 4

  vpc_settings {
    vpc_id     = "vpc-0a1b2c3d4e5f60718"
    subnet_ids = ["subnet-0a1b2c3d4e5f60718", "subnet-0f1e2d3c4b5a69788"]
  }
}

# The managed directory in a second Region, at that Region's prices.
resource "aws_directory_service_region" "abroad" {
  directory_id = aws_directory_service_directory.managed.id
  region_name  = "us-east-1"

  vpc_settings {
    vpc_id     = "vpc-0a1b2c3d4e5f60718"
    subnet_ids = ["subnet-0a1b2c3d4e5f60718", "subnet-0f1e2d3c4b5a69788"]
  }
}

resource "aws_directory_service_shared_directory" "sister" {
  directory_id = aws_directory_service_directory.managed.id

  target {
    id = "444455556666"
  }
}

resource "aws_directory_service_shared_directory" "partner" {
  directory_id = aws_directory_service_directory.wide.id

  target {
    id = "111122223333"
  }
}
