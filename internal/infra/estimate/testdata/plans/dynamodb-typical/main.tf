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

# Each global index has capacity of its own.
resource "aws_dynamodb_table" "orders" {
  name           = "orders"
  hash_key       = "id"
  read_capacity  = 40
  write_capacity = 20

  attribute {
    name = "id"
    type = "S"
  }

  attribute {
    name = "customer"
    type = "S"
  }

  attribute {
    name = "day"
    type = "S"
  }

  global_secondary_index {
    name            = "by-customer"
    hash_key        = "customer"
    projection_type = "ALL"
    read_capacity   = 15
    write_capacity  = 10
  }

  global_secondary_index {
    name            = "by-day"
    hash_key        = "day"
    projection_type = "KEYS_ONLY"
    read_capacity   = 5
    write_capacity  = 4
  }

  point_in_time_recovery {
    enabled = true
  }
}

resource "aws_dynamodb_table" "sessions" {
  name             = "sessions"
  billing_mode     = "PAY_PER_REQUEST"
  hash_key         = "id"
  stream_enabled   = true
  stream_view_type = "NEW_IMAGE"

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_table" "archive" {
  name           = "archive"
  table_class    = "STANDARD_INFREQUENT_ACCESS"
  hash_key       = "id"
  read_capacity  = 8
  write_capacity = 6

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_table" "audit" {
  name         = "audit"
  billing_mode = "PAY_PER_REQUEST"
  table_class  = "STANDARD_INFREQUENT_ACCESS"
  hash_key     = "id"

  attribute {
    name = "id"
    type = "S"
  }
}

# A global table: its writes are replicated ones.
resource "aws_dynamodb_table" "profiles" {
  name             = "profiles"
  billing_mode     = "PAY_PER_REQUEST"
  hash_key         = "id"
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

  attribute {
    name = "id"
    type = "S"
  }

  replica {
    region_name            = "us-east-1"
    point_in_time_recovery = true
  }

  # The invented price list has no prices of this Region.
  replica {
    region_name = "eu-west-1"
  }
}

resource "aws_dynamodb_table" "history" {
  name             = "history"
  billing_mode     = "PAY_PER_REQUEST"
  table_class      = "STANDARD_INFREQUENT_ACCESS"
  hash_key         = "id"
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

  attribute {
    name = "id"
    type = "S"
  }

  replica {
    region_name = "us-east-1"
  }
}

resource "aws_dynamodb_table" "stock" {
  name             = "stock"
  hash_key         = "id"
  read_capacity    = 12
  write_capacity   = 7
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

  attribute {
    name = "id"
    type = "S"
  }

  replica {
    region_name = "us-east-1"
  }
}

resource "aws_dynamodb_table" "logs" {
  name             = "logs"
  table_class      = "STANDARD_INFREQUENT_ACCESS"
  hash_key         = "id"
  read_capacity    = 3
  write_capacity   = 2
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

  attribute {
    name = "id"
    type = "S"
  }

  replica {
    region_name = "us-east-1"
  }
}

# It scales, so the usage file says what capacity it has on average.
resource "aws_dynamodb_table" "search" {
  name           = "search"
  hash_key       = "id"
  read_capacity  = 5
  write_capacity = 5

  attribute {
    name = "id"
    type = "S"
  }
}

# Loaded from a bucket and warmed before its first day, each charged once.
resource "aws_dynamodb_table" "imported" {
  name         = "imported"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "id"

  attribute {
    name = "id"
    type = "S"
  }

  warm_throughput {
    read_units_per_second  = 13000
    write_units_per_second = 5000
  }

  import_table {
    input_format = "DYNAMODB_JSON"

    s3_bucket_source {
      bucket = "example-export"
    }
  }
}
