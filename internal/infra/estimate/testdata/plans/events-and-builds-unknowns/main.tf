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

# Values that no plan knows before the apply.
resource "terraform_data" "later" {
  input = "later"
}

resource "aws_cloudwatch_event_bus" "later" {
  name              = "later"
  event_source_name = terraform_data.later.output
}

resource "aws_cloudwatch_event_target" "later" {
  rule = "orders"
  arn  = terraform_data.later.output
}

resource "aws_cloudwatch_event_archive" "unstated" {
  name             = "unstated"
  event_source_arn = "arn:aws:events:eu-central-1:123456789012:event-bus/orders"
}

resource "aws_cloudwatch_event_api_destination" "unstated" {
  name                = "unstated"
  invocation_endpoint = "https://example.com/hook"
  http_method         = "POST"
  connection_arn      = "arn:aws:events:eu-central-1:123456789012:connection/partner/11111111-2222-3333-4444-555555555555"
}

resource "aws_pipes_pipe" "unstated" {
  name     = "unstated"
  role_arn = "arn:aws:iam::123456789012:role/pipe"
  source   = "arn:aws:sqs:eu-central-1:123456789012:orders"
  target   = "arn:aws:sqs:eu-central-1:123456789012:shipping"
}

resource "aws_config_conformance_pack" "unstated" {
  name          = "unstated"
  template_body = "Resources: {}"
}

resource "aws_glue_crawler" "unstated" {
  name          = "unstated"
  role          = "arn:aws:iam::123456789012:role/glue"
  database_name = "raw"

  s3_target {
    path = "s3://example/raw"
  }
}

resource "aws_vpc_peering_connection" "later" {
  vpc_id      = "vpc-0123456789abcdef0"
  peer_vpc_id = "vpc-0fedcba9876543210"
  peer_region = terraform_data.later.output
}

resource "aws_vpc_peering_connection" "unstated" {
  vpc_id      = "vpc-0123456789abcdef0"
  peer_vpc_id = "vpc-0fedcba9876543210"
}

resource "aws_vpc_peering_connection" "abroad" {
  vpc_id      = "vpc-0123456789abcdef0"
  peer_vpc_id = "vpc-0fedcba9876543210"
  peer_region = "us-east-1"
}

resource "aws_service_discovery_service" "unstated" {
  name = "unstated"
}

resource "aws_route53_resolver_endpoint" "later" {
  direction                    = "INBOUND"
  rni_enhanced_metrics_enabled = terraform_data.later.output == "yes"
  security_group_ids           = ["sg-0123456789abcdef0"]

  ip_address {
    subnet_id = terraform_data.later.output
  }
  ip_address {
    subnet_id = "subnet-0fedcba9876543210"
  }
}

resource "aws_codepipeline" "later" {
  name          = "later"
  role_arn      = "arn:aws:iam::123456789012:role/pipeline"
  pipeline_type = terraform_data.later.output

  artifact_store {
    type     = "S3"
    location = "example-artifacts"
  }

  stage {
    name = "Source"
    action {
      name             = "Source"
      category         = "Source"
      owner            = "AWS"
      provider         = "S3"
      version          = "1"
      output_artifacts = ["source"]
      configuration    = { S3Bucket = "example", S3ObjectKey = "app.zip" }
    }
  }

  stage {
    name = "Deploy"
    action {
      name            = "Deploy"
      category        = "Deploy"
      owner           = "AWS"
      provider        = "S3"
      version         = "1"
      input_artifacts = ["source"]
      configuration   = { BucketName = "example", Extract = "true" }
    }
  }
}

resource "aws_codepipeline" "unstated" {
  name          = "unstated"
  role_arn      = "arn:aws:iam::123456789012:role/pipeline"
  pipeline_type = "V2"

  artifact_store {
    type     = "S3"
    location = "example-artifacts"
  }

  stage {
    name = "Source"
    action {
      name             = "Source"
      category         = "Source"
      owner            = "AWS"
      provider         = "S3"
      version          = "1"
      output_artifacts = ["source"]
      configuration    = { S3Bucket = "example", S3ObjectKey = "app.zip" }
    }
  }

  stage {
    name = "Deploy"
    action {
      name            = "Deploy"
      category        = "Deploy"
      owner           = "AWS"
      provider        = "S3"
      version         = "1"
      input_artifacts = ["source"]
      configuration   = { BucketName = "example", Extract = "true" }
    }
  }
}

resource "aws_codebuild_project" "later" {
  name         = "later"
  service_role = "arn:aws:iam::123456789012:role/build"

  artifacts {
    type = "NO_ARTIFACTS"
  }

  environment {
    compute_type = "BUILD_GENERAL1_SMALL"
    image        = "example"
    type         = terraform_data.later.output

  }

  source {
    type     = "GITHUB"
    location = "https://github.com/example/app.git"
  }
}

resource "aws_codebuild_project" "unsold" {
  name         = "unsold"
  service_role = "arn:aws:iam::123456789012:role/build"

  artifacts {
    type = "NO_ARTIFACTS"
  }

  environment {
    compute_type = "BUILD_GENERAL1_SMALL"
    image        = "example"
    type         = "WINDOWS_SERVER_2019_CONTAINER"

  }

  source {
    type     = "GITHUB"
    location = "https://github.com/example/app.git"
  }
}

resource "aws_codebuild_project" "unsold_lambda" {
  name         = "unsold_lambda"
  service_role = "arn:aws:iam::123456789012:role/build"

  artifacts {
    type = "NO_ARTIFACTS"
  }

  environment {
    compute_type = "BUILD_GENERAL1_SMALL"
    image        = "example"
    type         = "ARM_LAMBDA_CONTAINER"

  }

  source {
    type     = "GITHUB"
    location = "https://github.com/example/app.git"
  }
}

resource "aws_codebuild_project" "unstated" {
  name         = "unstated"
  service_role = "arn:aws:iam::123456789012:role/build"

  artifacts {
    type = "NO_ARTIFACTS"
  }

  environment {
    compute_type = "BUILD_LAMBDA_4GB"
    image        = "example"
    type         = "LINUX_LAMBDA_CONTAINER"

  }

  source {
    type     = "GITHUB"
    location = "https://github.com/example/app.git"
  }
}
