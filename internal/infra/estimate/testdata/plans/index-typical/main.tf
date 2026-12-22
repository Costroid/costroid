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

resource "aws_dynamodb_table" "orders" {
  name           = "orders"
  hash_key       = "id"
  read_capacity  = 10
  write_capacity = 5

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_global_secondary_index" "orders_by_day" {
  table_name = aws_dynamodb_table.orders.name
  index_name = "orders_by_day"

  projection {
    projection_type = "ALL"
  }

  provisioned_throughput {
    read_capacity_units  = 12
    write_capacity_units = 6
  }

  key_schema {
    attribute_name = "day"
    attribute_type = "S"
    key_type       = "HASH"
  }
}

resource "aws_dynamodb_table" "archive" {
  name           = "archive"
  hash_key       = "id"
  table_class    = "STANDARD_INFREQUENT_ACCESS"
  read_capacity  = 2
  write_capacity = 1

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_global_secondary_index" "archive_by_day" {
  table_name = aws_dynamodb_table.archive.name
  index_name = "archive_by_day"

  projection {
    projection_type = "ALL"
  }

  provisioned_throughput {
    read_capacity_units  = 3
    write_capacity_units = 2
  }

  key_schema {
    attribute_name = "day"
    attribute_type = "S"
    key_type       = "HASH"
  }
}

resource "aws_dynamodb_table" "sessions" {
  name         = "sessions"
  hash_key     = "id"
  billing_mode = "PAY_PER_REQUEST"

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_global_secondary_index" "sessions_by_day" {
  table_name = aws_dynamodb_table.sessions.name
  index_name = "sessions_by_day"

  projection {
    projection_type = "ALL"
  }

  key_schema {
    attribute_name = "day"
    attribute_type = "S"
    key_type       = "HASH"
  }
}

resource "aws_dynamodb_table" "audit" {
  name         = "audit"
  hash_key     = "id"
  billing_mode = "PAY_PER_REQUEST"
  table_class  = "STANDARD_INFREQUENT_ACCESS"

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_global_secondary_index" "audit_by_day" {
  table_name = aws_dynamodb_table.audit.name
  index_name = "audit_by_day"

  projection {
    projection_type = "ALL"
  }

  warm_throughput = {
    read_units_per_second  = 13000
    write_units_per_second = 5000
  }

  key_schema {
    attribute_name = "day"
    attribute_type = "S"
    key_type       = "HASH"
  }
}

resource "aws_dynamodb_table" "profiles" {
  name             = "profiles"
  hash_key         = "id"
  billing_mode     = "PAY_PER_REQUEST"
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

  replica {
    region_name = "us-east-1"
  }

  attribute {
    name = "id"
    type = "S"
  }
}

resource "aws_dynamodb_global_secondary_index" "profiles_by_day" {
  table_name = aws_dynamodb_table.profiles.name
  index_name = "profiles_by_day"

  projection {
    projection_type = "ALL"
  }

  key_schema {
    attribute_name = "day"
    attribute_type = "S"
    key_type       = "HASH"
  }
}

# Its table is not in the plan.
resource "aws_dynamodb_global_secondary_index" "elsewhere" {
  table_name = "elsewhere"
  index_name = "by_day"

  projection {
    projection_type = "KEYS_ONLY"
  }

  provisioned_throughput {
    read_capacity_units  = 5
    write_capacity_units = 5
  }

  key_schema {
    attribute_name = "day"
    attribute_type = "S"
    key_type       = "HASH"
  }
}
