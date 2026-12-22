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

resource "terraform_data" "edition" {
  input = "Standard"
}

# The edition is not known until apply.
resource "aws_directory_service_directory" "later" {
  name     = "later.example.com"
  password = "Invented-pass-1"
  type     = "MicrosoftAD"
  edition  = terraform_data.edition.output

  vpc_settings {
    vpc_id     = "vpc-0a1b2c3d4e5f60718"
    subnet_ids = ["subnet-0a1b2c3d4e5f60718", "subnet-0f1e2d3c4b5a69788"]
  }
}

resource "aws_directory_service_region" "later" {
  directory_id = aws_directory_service_directory.later.id
  region_name  = "us-east-1"

  vpc_settings {
    vpc_id     = "vpc-0a1b2c3d4e5f60718"
    subnet_ids = ["subnet-0a1b2c3d4e5f60718", "subnet-0f1e2d3c4b5a69788"]
  }
}

# Of a directory outside the plan.
resource "aws_directory_service_region" "elsewhere" {
  directory_id = "d-1234567890"
  region_name  = "us-east-1"

  vpc_settings {
    vpc_id     = "vpc-0a1b2c3d4e5f60718"
    subnet_ids = ["subnet-0a1b2c3d4e5f60718", "subnet-0f1e2d3c4b5a69788"]
  }
}

resource "aws_directory_service_shared_directory" "elsewhere" {
  directory_id = "d-1234567890"

  target {
    id = "111122223333"
  }
}
