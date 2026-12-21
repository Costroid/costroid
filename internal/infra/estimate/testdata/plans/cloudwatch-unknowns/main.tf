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

resource "terraform_data" "later" {
  input = 10
}

# Its period, and so its price, is not known until apply.
resource "aws_cloudwatch_metric_alarm" "either" {
  alarm_name          = "either"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  metric_name         = "queue_depth"
  namespace           = "example"
  period              = terraform_data.later.output
  statistic           = "Maximum"
  threshold           = 100
}

resource "aws_cloudwatch_metric_alarm" "fleet" {
  alarm_name          = "fleet"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 1
  threshold           = 90

  metric_query {
    id          = "busiest"
    expression  = "SELECT MAX(CPUUtilization) FROM SCHEMA(\"AWS/EC2\", InstanceId)"
    period      = 300
    return_data = true
  }
}

resource "aws_cloudwatch_metric_alarm" "samples" {
  alarm_name = "samples"

  evaluation_criteria {
    promql_criteria {
      query = "rate(errors_total[5m]) > 1"
    }
  }

  evaluation_interval = 60
}

# What the expression reads is not known until apply.
resource "aws_cloudwatch_metric_alarm" "unread" {
  alarm_name          = "unread"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 1
  threshold           = 90

  metric_query {
    id          = "later"
    expression  = "SELECT MAX(CPUUtilization) FROM \"${terraform_data.later.id}\""
    period      = 300
    return_data = true
  }
}

resource "aws_cloudwatch_log_group" "delivery" {
  name            = "delivery"
  log_group_class = "DELIVERY"
}

resource "aws_cloudwatch_log_group" "class" {
  name            = "class"
  log_group_class = terraform_data.later.id
}
