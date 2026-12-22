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

# A replica has the capacity of its table.
resource "aws_dynamodb_table" "orders" {
  name             = "orders"
  read_capacity    = 20
  write_capacity   = 8
  hash_key         = "id"
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_table_replica" "orders" {
  global_table_arn       = aws_dynamodb_table.orders.arn
  region                 = "us-east-1"
  point_in_time_recovery = true
}

resource "aws_dynamodb_table" "sessions" {
  name             = "sessions"
  billing_mode     = "PAY_PER_REQUEST"
  hash_key         = "id"
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_table_replica" "sessions" {
  global_table_arn = aws_dynamodb_table.sessions.arn
  region           = "us-east-1"
}

# It keeps its copy in another class than its table does.
resource "aws_dynamodb_table" "events" {
  name             = "events"
  billing_mode     = "PAY_PER_REQUEST"
  hash_key         = "id"
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_table_replica" "events" {
  global_table_arn     = aws_dynamodb_table.events.arn
  region               = "us-east-1"
  table_class_override = "STANDARD_INFREQUENT_ACCESS"
}

resource "aws_dynamodb_table" "archive" {
  name             = "archive"
  read_capacity    = 6
  write_capacity   = 3
  table_class      = "STANDARD_INFREQUENT_ACCESS"
  hash_key         = "id"
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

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
    read_capacity   = 2
    write_capacity  = 1
  }
}

resource "aws_dynamodb_table_replica" "archive" {
  global_table_arn = aws_dynamodb_table.archive.arn
  region           = "us-east-1"
}
