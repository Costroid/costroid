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

# A standard parameter is free, and an advanced one is not.
resource "aws_ssm_parameter" "plain" {
  name  = "/app/plain"
  type  = "String"
  value = "invented"
}

resource "aws_ssm_parameter" "advanced" {
  name  = "/app/advanced"
  type  = "SecureString"
  tier  = "Advanced"
  value = "invented"
}

resource "aws_ssm_parameter" "tiered" {
  name  = "/app/tiered"
  type  = "String"
  tier  = "Intelligent-Tiering"
  value = "invented"
}

resource "aws_cloudwatch_dashboard" "app" {
  dashboard_name = "app"
  dashboard_body = jsonencode({ widgets = [] })
}

resource "aws_cloudwatch_log_group" "app" {
  name = "/app"
}

resource "aws_cloudwatch_log_group" "rare" {
  name            = "/rare"
  log_group_class = "INFREQUENT_ACCESS"
}

resource "aws_cloudwatch_log_metric_filter" "errors" {
  name           = "errors"
  log_group_name = aws_cloudwatch_log_group.app.name
  pattern        = "ERROR"

  metric_transformation {
    name      = "Errors"
    namespace = "App"
    value     = "1"
  }
}

# A metric for each value of a dimension, enough for all four price tiers.
resource "aws_cloudwatch_log_metric_filter" "codes" {
  name           = "codes"
  log_group_name = aws_cloudwatch_log_group.app.name
  pattern        = "[ip, code]"

  metric_transformation {
    name       = "Codes"
    namespace  = "App"
    value      = "1"
    dimensions = { code = "$code" }
  }
}

resource "aws_cloudwatch_metric_stream" "all" {
  name          = "all"
  role_arn      = "arn:aws:iam::123456789012:role/stream"
  firehose_arn  = "arn:aws:firehose:eu-central-1:123456789012:deliverystream/metrics"
  output_format = "json"

  statistics_configuration {
    additional_statistics = ["p99"]

    include_metric {
      metric_name = "Latency"
      namespace   = "AWS/ApplicationELB"
    }
  }
}

# Flow logs to each place they can go.
resource "aws_flow_log" "group" {
  vpc_id          = "vpc-0123456789abcdef0"
  traffic_type    = "ALL"
  iam_role_arn    = "arn:aws:iam::123456789012:role/flow"
  log_destination = aws_cloudwatch_log_group.app.arn
}

resource "aws_flow_log" "rare" {
  vpc_id          = "vpc-0123456789abcdef0"
  traffic_type    = "REJECT"
  iam_role_arn    = "arn:aws:iam::123456789012:role/flow"
  log_destination = aws_cloudwatch_log_group.rare.arn
}

resource "aws_flow_log" "bucket" {
  vpc_id               = "vpc-0123456789abcdef0"
  traffic_type         = "ALL"
  log_destination_type = "s3"
  log_destination      = "arn:aws:s3:::example-flow-logs"
}

resource "aws_flow_log" "parquet" {
  vpc_id               = "vpc-0123456789abcdef0"
  traffic_type         = "ALL"
  log_destination_type = "s3"
  log_destination      = "arn:aws:s3:::example-flow-logs"

  destination_options {
    file_format = "parquet"
  }
}

resource "aws_flow_log" "stream" {
  vpc_id               = "vpc-0123456789abcdef0"
  traffic_type         = "ALL"
  log_destination_type = "kinesis-data-firehose"
  log_destination      = "arn:aws:firehose:eu-central-1:123456789012:deliverystream/flow"
}
