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

resource "aws_cloudformation_stack" "network" {
  name          = "network"
  template_body = jsonencode({ Resources = { Topic = { Type = "AWS::SNS::Topic" } } })
}

resource "aws_cloudformation_stack" "hooks" {
  name         = "hooks"
  template_url = "https://example.s3.amazonaws.com/hooks.json"
}

resource "aws_cloudformation_stack_set" "baseline" {
  name                    = "baseline"
  administration_role_arn = "arn:aws:iam::123456789012:role/admin"
  template_body           = jsonencode({ Resources = { Topic = { Type = "AWS::SNS::Topic" } } })
}

resource "aws_cloudformation_stack_set" "plain" {
  name                    = "plain"
  administration_role_arn = "arn:aws:iam::123456789012:role/admin"
  template_body           = jsonencode({ Resources = { Topic = { Type = "AWS::SNS::Topic" } } })
}

resource "aws_cloudformation_stack_instances" "baseline" {
  stack_set_name = aws_cloudformation_stack_set.baseline.name
  regions        = ["eu-central-1"]
  accounts       = ["123456789012"]
}

resource "aws_cloudfront_monitoring_subscription" "on" {
  distribution_id = "E1ABCDEFGHIJKL"

  monitoring_subscription {
    realtime_metrics_subscription_config {
      realtime_metrics_subscription_status = "Enabled"
    }
  }
}

resource "aws_cloudfront_monitoring_subscription" "off" {
  distribution_id = "E1ABCDEFGHIJKL"

  monitoring_subscription {
    realtime_metrics_subscription_config {
      realtime_metrics_subscription_status = "Disabled"
    }
  }
}
