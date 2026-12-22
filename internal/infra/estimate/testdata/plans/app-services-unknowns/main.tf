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

# Its output is not known until the apply, and neither is what hangs on it.
resource "terraform_data" "late" {
  input = "late"
}

resource "aws_appsync_graphql_api" "late" {
  name = "late"
  authentication_type = "API_KEY"
  api_type = terraform_data.late.output == "x" ? "GRAPHQL" : "MERGED"
}

resource "aws_appsync_api_cache" "late" {
  api_id = aws_appsync_graphql_api.late.id
  api_caching_behavior = "FULL_REQUEST_CACHING"
  ttl = 300
  type = terraform_data.late.output == "x" ? "SMALL" : "T2_MEDIUM"
}

resource "aws_amplify_app" "platform" {
  name = "platform"
  platform = terraform_data.late.output == "x" ? "WEB" : "WEB_COMPUTE"
}

resource "aws_amplify_app" "machine" {
  name = "machine"

  job_config {
    build_compute_type = terraform_data.late.output == "x" ? "STANDARD_8GB" : "LARGE_16GB"
  }
}

resource "aws_wafv2_web_acl_association" "late" {
  resource_arn = terraform_data.late.output == "x" ? aws_amplify_app.platform.arn : aws_amplify_app.machine.arn
  web_acl_arn = "arn:aws:wafv2:us-east-1:123456789012:global/webacl/shop/1"
}

resource "aws_codebuild_fleet" "kind" {
  name = "kind"
  environment_type = terraform_data.late.output == "x" ? "LINUX_CONTAINER" : "ARM_CONTAINER"
  compute_type = "BUILD_GENERAL1_SMALL"
  base_capacity = 1
}

resource "aws_codebuild_fleet" "size" {
  name = "size"
  environment_type = "LINUX_CONTAINER"
  compute_type = terraform_data.late.output == "x" ? "BUILD_GENERAL1_SMALL" : "CUSTOM_INSTANCE_TYPE"
  base_capacity = 1
}

resource "aws_codebuild_fleet" "count" {
  name = "count"
  environment_type = "LINUX_CONTAINER"
  compute_type = "BUILD_GENERAL1_SMALL"
  base_capacity = terraform_data.late.output == "x" ? 1 : 2
}

resource "aws_codebuild_fleet" "attributes" {
  name = "attributes"
  environment_type = "LINUX_CONTAINER"
  compute_type = "ATTRIBUTE_BASED_COMPUTE"
  base_capacity = 1

  compute_configuration {
    vcpu = terraform_data.late.output == "x" ? 4 : 36
    memory = 72
  }
}

resource "aws_codebuild_fleet" "instance" {
  name = "instance"
  environment_type = "LINUX_EC2"
  compute_type = "CUSTOM_INSTANCE_TYPE"
  base_capacity = 1

  compute_configuration {
    instance_type = terraform_data.late.output == "x" ? "m7i.2xlarge" : "c7g.2xlarge"
    disk = terraform_data.late.output == "x" ? 0 : 100
  }
}

resource "aws_codebuild_fleet" "overflow" {
  name = "overflow"
  environment_type = "LINUX_CONTAINER"
  compute_type = "BUILD_GENERAL1_SMALL"
  base_capacity = 1
  overflow_behavior = terraform_data.late.output == "x" ? "QUEUE" : "ON_DEMAND"
}
