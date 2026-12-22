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

resource "terraform_data" "capacity" {
  input = 25
}

# The plan does not know its table's capacity to write, so the replica's is
# not known either.
resource "aws_dynamodb_table" "orders" {
  name             = "orders"
  read_capacity    = 20
  write_capacity   = terraform_data.capacity.output
  hash_key         = "id"
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_table_replica" "orders" {
  global_table_arn = aws_dynamodb_table.orders.arn
  region           = "us-east-1"
}

# Its table is not in the plan.
resource "aws_dynamodb_table_replica" "elsewhere" {
  global_table_arn = "arn:aws:dynamodb:eu-central-1:000000000000:table/elsewhere"
  region           = "us-east-1"
}
