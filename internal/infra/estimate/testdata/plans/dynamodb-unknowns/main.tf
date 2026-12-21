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

resource "terraform_data" "size" {
  input = 10
}

resource "terraform_data" "mode" {
  input = "PAY_PER_REQUEST"
}

# The plan does not know the table's capacity.
resource "aws_dynamodb_table" "table" {
  name           = "table"
  hash_key       = "id"
  read_capacity  = terraform_data.size.output
  write_capacity = 5

  attribute {
    name = "id"
    type = "S"
  }
}

# The plan does not know one index's.
resource "aws_dynamodb_table" "index" {
  name           = "index"
  hash_key       = "id"
  read_capacity  = 5
  write_capacity = 5

  attribute {
    name = "id"
    type = "S"
  }

  attribute {
    name = "day"
    type = "S"
  }

  global_secondary_index {
    name            = "by-day"
    hash_key        = "day"
    projection_type = "ALL"
    read_capacity   = 5
    write_capacity  = terraform_data.size.output
  }
}

# The plan does not know whether it is billed by request.
resource "aws_dynamodb_table" "billing" {
  name         = "billing"
  billing_mode = terraform_data.mode.output
  hash_key     = "id"

  attribute {
    name = "id"
    type = "S"
  }
}
