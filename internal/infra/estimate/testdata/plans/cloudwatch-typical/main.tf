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

resource "aws_lb" "web" {
  name     = "web"
  internal = true
  subnets  = ["subnet-00000000000000001", "subnet-00000000000000002"]
}

# Two metrics and the expression over them: billed for the two. The load
# balancer's name in them is not known until apply.
resource "aws_cloudwatch_metric_alarm" "errors" {
  alarm_name          = "errors"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  threshold           = 5

  metric_query {
    id          = "rate"
    expression  = "100 * errors / requests"
    return_data = true
  }

  metric_query {
    id = "errors"

    metric {
      metric_name = "HTTPCode_Target_5XX_Count"
      namespace   = "AWS/ApplicationELB"
      period      = 60
      stat        = "Sum"
      dimensions  = { LoadBalancer = aws_lb.web.arn_suffix }
    }
  }

  metric_query {
    id = "requests"

    metric {
      metric_name = "RequestCount"
      namespace   = "AWS/ApplicationELB"
      period      = 60
      stat        = "Sum"
      dimensions  = { LoadBalancer = aws_lb.web.arn_suffix }
    }
  }
}

# The metric and the two of its band.
resource "aws_cloudwatch_metric_alarm" "unusual" {
  alarm_name          = "unusual"
  comparison_operator = "GreaterThanUpperThreshold"
  evaluation_periods  = 2
  threshold_metric_id = "band"

  metric_query {
    id          = "band"
    expression  = "ANOMALY_DETECTION_BAND(cpu)"
    return_data = true
  }

  metric_query {
    id          = "cpu"
    return_data = true

    metric {
      metric_name = "CPUUtilization"
      namespace   = "AWS/EC2"
      period      = 120
      stat        = "Average"
    }
  }
}

resource "aws_cloudwatch_metric_alarm" "fast" {
  alarm_name          = "fast"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  metric_name         = "queue_depth"
  namespace           = "example"
  period              = 10
  statistic           = "Maximum"
  threshold           = 100
}

# High resolution by the period of its metric.
resource "aws_cloudwatch_metric_alarm" "fast_ratio" {
  alarm_name          = "fast-ratio"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  threshold           = 1

  metric_query {
    id          = "scaled"
    expression  = "depth / 100"
    return_data = true
  }

  metric_query {
    id = "depth"

    metric {
      metric_name = "queue_depth"
      namespace   = "example"
      period      = 30
      stat        = "Maximum"
    }
  }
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

resource "aws_cloudwatch_composite_alarm" "page" {
  alarm_name = "page"
  alarm_rule = "ALARM(errors) AND ALARM(fast)"
}

resource "aws_cloudwatch_log_group" "app" {
  name              = "app"
  retention_in_days = 30
}

resource "aws_cloudwatch_log_group" "audit" {
  name            = "audit"
  log_group_class = "INFREQUENT_ACCESS"
}

# High resolution, with the two metrics of its band.
resource "aws_cloudwatch_metric_alarm" "fast_unusual" {
  alarm_name          = "fast-unusual"
  comparison_operator = "GreaterThanUpperThreshold"
  evaluation_periods  = 2
  threshold_metric_id = "band"

  metric_query {
    id          = "band"
    expression  = "ANOMALY_DETECTION_BAND(depth)"
    return_data = true
  }

  metric_query {
    id          = "depth"
    return_data = true

    metric {
      metric_name = "queue_depth"
      namespace   = "example"
      period      = 10
      stat        = "Maximum"
    }
  }
}

# Once a minute is still the standard price.
resource "aws_cloudwatch_metric_alarm" "steady" {
  alarm_name          = "steady"
  comparison_operator = "LessThanThreshold"
  evaluation_periods  = 5
  threshold           = 1

  metric_query {
    id          = "smooth"
    expression  = "FILL(requests, 0)"
    period      = 60
    return_data = true
  }

  metric_query {
    id = "requests"

    metric {
      metric_name = "requests"
      namespace   = "example"
      period      = 60
      stat        = "Sum"
    }
  }
}

resource "aws_cloudwatch_log_group" "build" {
  name = "build"
}
