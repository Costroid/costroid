terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "6.75.0" }
  }
}

# No AWS account: invented keys, and a plan with -refresh=false.
provider "aws" {
  region                      = "eu-central-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
}

variable "period" {
  type    = number
  default = null
}

# Each alarm reads one metric, and terraform.tfstate has it at another
# threshold. The state of removed_ alarms has a period of 10 seconds on the
# expression, which makes a high-resolution alarm, and quicker is given one. The
# plan states a period of 0 for the others.
resource "aws_cloudwatch_metric_alarm" "kept" {
  alarm_name          = "kept"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  threshold           = 7
  metric_query {
    id          = "rate"
    expression  = "errors / 2"
    return_data = true
  }
  metric_query {
    id = "errors"
    metric {
      metric_name = "HTTPCode_Target_5XX_Count"
      namespace   = "AWS/ApplicationELB"
      period      = 60
      stat        = "Sum"
      dimensions  = { LoadBalancer = "app/web/1" }
    }
  }
}

resource "aws_cloudwatch_metric_alarm" "kept_dynamic" {
  alarm_name          = "kept_dynamic"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  threshold           = 7
  dynamic "metric_query" {
    for_each = [1]
    content {
      id          = "rate"
      expression  = "errors / 2"
      return_data = true
    }
  }
  dynamic "metric_query" {
    for_each = [1]
    content {
      id = "errors"
      metric {
        metric_name = "HTTPCode_Target_5XX_Count"
        namespace   = "AWS/ApplicationELB"
        period      = 60
        stat        = "Sum"
        dimensions  = { LoadBalancer = "app/web/1" }
      }
    }
  }
}

resource "aws_cloudwatch_metric_alarm" "kept_variable" {
  alarm_name          = "kept_variable"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  threshold           = 7
  metric_query {
    id          = "rate"
    expression  = "errors / 2"
    return_data = true
    period      = var.period
  }
  metric_query {
    id = "errors"
    metric {
      metric_name = "HTTPCode_Target_5XX_Count"
      namespace   = "AWS/ApplicationELB"
      period      = 60
      stat        = "Sum"
      dimensions  = { LoadBalancer = "app/web/1" }
    }
  }
}

resource "aws_cloudwatch_metric_alarm" "removed" {
  alarm_name          = "removed"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  threshold           = 7
  metric_query {
    id          = "rate"
    expression  = "errors / 2"
    return_data = true
  }
  metric_query {
    id = "errors"
    metric {
      metric_name = "HTTPCode_Target_5XX_Count"
      namespace   = "AWS/ApplicationELB"
      period      = 60
      stat        = "Sum"
      dimensions  = { LoadBalancer = "app/web/1" }
    }
  }
}

resource "aws_cloudwatch_metric_alarm" "removed_variable" {
  alarm_name          = "removed_variable"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  threshold           = 7
  metric_query {
    id          = "rate"
    expression  = "errors / 2"
    return_data = true
    period      = var.period
  }
  metric_query {
    id = "errors"
    metric {
      metric_name = "HTTPCode_Target_5XX_Count"
      namespace   = "AWS/ApplicationELB"
      period      = 60
      stat        = "Sum"
      dimensions  = { LoadBalancer = "app/web/1" }
    }
  }
}

resource "aws_cloudwatch_metric_alarm" "removed_dynamic" {
  alarm_name          = "removed_dynamic"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  threshold           = 7
  dynamic "metric_query" {
    for_each = [1]
    content {
      id          = "rate"
      expression  = "errors / 2"
      return_data = true
    }
  }
  dynamic "metric_query" {
    for_each = [1]
    content {
      id = "errors"
      metric {
        metric_name = "HTTPCode_Target_5XX_Count"
        namespace   = "AWS/ApplicationELB"
        period      = 60
        stat        = "Sum"
        dimensions  = { LoadBalancer = "app/web/1" }
      }
    }
  }
}

resource "aws_cloudwatch_metric_alarm" "quicker" {
  alarm_name          = "quicker"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  threshold           = 7
  metric_query {
    id          = "rate"
    expression  = "errors / 2"
    return_data = true
    period      = 10
  }
  metric_query {
    id = "errors"
    metric {
      metric_name = "HTTPCode_Target_5XX_Count"
      namespace   = "AWS/ApplicationELB"
      period      = 60
      stat        = "Sum"
      dimensions  = { LoadBalancer = "app/web/1" }
    }
  }
}
