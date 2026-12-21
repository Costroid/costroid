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

# x86_64 and 128 MB, as a function that states neither has.
resource "aws_lambda_function" "hook" {
  function_name = "hook"
  role          = "arn:aws:iam::000000000000:role/hook"
  runtime       = "python3.14"
  handler       = "hook.handler"
  s3_bucket     = "example-code"
  s3_key        = "hook.zip"
}

resource "aws_lambda_function" "resize" {
  function_name = "resize"
  role          = "arn:aws:iam::000000000000:role/resize"
  package_type  = "Image"
  image_uri     = "000000000000.dkr.ecr.eu-central-1.amazonaws.com/resize:1"
  architectures = ["arm64"]
  memory_size   = 1769

  ephemeral_storage {
    size = 2048
  }
}

# Enough to reach the last tier on x86_64.
resource "aws_lambda_function" "stream" {
  function_name = "stream"
  role          = "arn:aws:iam::000000000000:role/stream"
  runtime       = "nodejs24.x"
  handler       = "index.handler"
  s3_bucket     = "example-code"
  s3_key        = "stream.zip"
  architectures = ["x86_64"]
  memory_size   = 2048
}

# And to the last tier on Arm.
resource "aws_lambda_function" "scan" {
  function_name = "scan"
  role          = "arn:aws:iam::000000000000:role/scan"
  runtime       = "nodejs24.x"
  handler       = "index.handler"
  s3_bucket     = "example-code"
  s3_key        = "scan.zip"
  architectures = ["arm64"]
  memory_size   = 4096
}

resource "aws_lambda_function" "api" {
  function_name = "api"
  role          = "arn:aws:iam::000000000000:role/api"
  runtime       = "nodejs24.x"
  handler       = "index.handler"
  s3_bucket     = "example-code"
  s3_key        = "api.zip"
  architectures = ["arm64"]
  memory_size   = 512
  publish       = true
}

resource "aws_lambda_alias" "live" {
  name             = "live"
  function_name    = aws_lambda_function.api.function_name
  function_version = aws_lambda_function.api.version
}

resource "aws_lambda_provisioned_concurrency_config" "live" {
  function_name                     = aws_lambda_alias.live.function_name
  qualifier                         = aws_lambda_alias.live.name
  provisioned_concurrent_executions = 10
}

resource "aws_lambda_provisioned_concurrency_config" "hook" {
  function_name                     = aws_lambda_function.hook.function_name
  qualifier                         = "1"
  provisioned_concurrent_executions = 2
}

# On Arm with the memory a function has when it states none, and SnapStart
# turned off.
resource "aws_lambda_function" "small" {
  function_name = "small"
  role          = "arn:aws:iam::000000000000:role/small"
  runtime       = "python3.14"
  handler       = "small.handler"
  s3_bucket     = "example-code"
  s3_key        = "small.zip"
  architectures = ["arm64"]

  snap_start {
    apply_on = "None"
  }
}

# On x86_64 with more temporary storage than the free 512 MB.
resource "aws_lambda_function" "unpack" {
  function_name = "unpack"
  role          = "arn:aws:iam::000000000000:role/unpack"
  runtime       = "python3.14"
  handler       = "unpack.handler"
  s3_bucket     = "example-code"
  s3_key        = "unpack.zip"
  architectures = ["x86_64"]
  memory_size   = 1024

  ephemeral_storage {
    size = 1024
  }
}
