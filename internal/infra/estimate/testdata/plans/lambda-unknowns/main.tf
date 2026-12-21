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

resource "terraform_data" "sizing" {
  input = 1024
}

# The memory is not known until apply.
resource "aws_lambda_function" "sized" {
  function_name = "sized"
  role          = "arn:aws:iam::000000000000:role/sized"
  runtime       = "python3.14"
  handler       = "sized.handler"
  s3_bucket     = "example-code"
  s3_key        = "sized.zip"
  memory_size   = terraform_data.sizing.output
}

# Nor is the architecture.
resource "aws_lambda_function" "either" {
  function_name = "either"
  role          = "arn:aws:iam::000000000000:role/either"
  runtime       = "python3.14"
  handler       = "either.handler"
  s3_bucket     = "example-code"
  s3_key        = "either.zip"
  architectures = [terraform_data.sizing.id]
}

resource "aws_lambda_provisioned_concurrency_config" "sized" {
  function_name                     = aws_lambda_function.sized.function_name
  qualifier                         = "1"
  provisioned_concurrent_executions = 1
}

# The plan does not hold the function.
resource "aws_lambda_provisioned_concurrency_config" "elsewhere" {
  function_name                     = "made-elsewhere"
  qualifier                         = "live"
  provisioned_concurrent_executions = 1
}

resource "aws_lambda_function" "quick" {
  function_name = "quick"
  role          = "arn:aws:iam::000000000000:role/quick"
  runtime       = "python3.14"
  handler       = "quick.handler"
  s3_bucket     = "example-code"
  s3_key        = "quick.zip"

  snap_start {
    apply_on = "PublishedVersions"
  }

  tenancy_config {
    tenant_isolation_mode = "PER_TENANT"
  }
}

# SnapStart costs nothing on Java.
resource "aws_lambda_function" "java" {
  function_name = "java"
  role          = "arn:aws:iam::000000000000:role/java"
  runtime       = "java25"
  handler       = "example.Handler"
  s3_bucket     = "example-code"
  s3_key        = "java.zip"
  memory_size   = 256

  ephemeral_storage {
    size = terraform_data.sizing.output
  }

  snap_start {
    apply_on = "PublishedVersions"
  }
}

resource "aws_lambda_function" "steps" {
  function_name = "steps"
  role          = "arn:aws:iam::000000000000:role/steps"
  runtime       = "python3.14"
  handler       = "steps.handler"
  s3_bucket     = "example-code"
  s3_key        = "steps.zip"

  durable_config {
    execution_timeout = 3600
  }
}

resource "aws_lambda_function" "managed" {
  function_name = "managed"
  role          = "arn:aws:iam::000000000000:role/managed"
  runtime       = "python3.14"
  handler       = "managed.handler"
  s3_bucket     = "example-code"
  s3_key        = "managed.zip"
  memory_size   = 2048

  capacity_provider_config {
    lambda_managed_instances_capacity_provider_config {
      capacity_provider_arn = "arn:aws:lambda:eu-central-1:000000000000:capacity-provider:example"
    }
  }
}
