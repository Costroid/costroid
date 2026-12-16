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


resource "aws_db_instance" "main" {
  engine              = "postgres"
  instance_class      = "db.m7g.large"
  allocated_storage   = 20
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}
