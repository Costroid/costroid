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

# Every resource but late and plain runs before the change.
#
# The volume grows, and a volume that runs takes another type in place.
resource "aws_ebs_volume" "data" {
  availability_zone = "eu-central-1a"
  type              = "gp2"
  size              = 1200
}

# The version is past its standard support, and the class grows.
resource "aws_db_instance" "orders" {
  identifier          = "orders"
  engine              = "postgres"
  engine_version      = "13.20"
  instance_class      = "db.m7g.xlarge"
  multi_az            = false
  availability_zone   = "eu-central-1a"
  storage_type        = "gp3"
  allocated_storage   = 100
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# Another machine family stops the instance, so only a tag changes here.
resource "aws_instance" "web" {
  ami               = "ami-00000000000000000"
  instance_type     = "m4.large"
  availability_zone = "eu-central-1a"
  tags              = { team = "web" }
}

# Nothing changes.
resource "aws_ebs_volume" "still" {
  availability_zone = "eu-central-1a"
  type              = "gp2"
  size              = 1200
}

# The type of the first is known after apply, and the second states none.
resource "terraform_data" "late" {
  input = "gp2"
}

resource "aws_ebs_volume" "late" {
  availability_zone = "eu-central-1a"
  type              = terraform_data.late.output
  size              = 1200
}

resource "aws_ebs_volume" "plain" {
  availability_zone = "eu-central-1a"
  size              = 1200
}

# The storage grows, and AWS takes the database down to change its class.
resource "aws_db_instance" "stock" {
  identifier          = "stock"
  engine              = "postgres"
  engine_version      = "16.4"
  instance_class      = "db.t3.medium"
  multi_az            = false
  availability_zone   = "eu-central-1a"
  storage_type        = "gp3"
  allocated_storage   = 100
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}
