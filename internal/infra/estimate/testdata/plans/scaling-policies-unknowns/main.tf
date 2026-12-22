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

resource "aws_autoscaling_policy" "period" {
  name = "period"
  autoscaling_group_name = "workers"
  policy_type = "TargetTrackingScaling"

  target_tracking_configuration {
    target_value = 60

    customized_metric_specification {
      metric_name = "QueueDepth"
      namespace = "Example"
      statistic = "Average"
      period = terraform_data.late.output == "x" ? 10 : 60
    }
  }
}

resource "aws_autoscaling_policy" "scale_in" {
  name = "scale-in"
  autoscaling_group_name = "workers"
  policy_type = "TargetTrackingScaling"

  target_tracking_configuration {
    target_value = 60
    disable_scale_in = terraform_data.late.output == "x"

    predefined_metric_specification {
      predefined_metric_type = "ASGAverageCPUUtilization"
    }
  }
}

resource "aws_appautoscaling_policy" "metric" {
  name = "metric"
  policy_type = "TargetTrackingScaling"
  resource_id = "service/shop/web"
  scalable_dimension = "ecs:service:DesiredCount"
  service_namespace = "ecs"

  target_tracking_scaling_policy_configuration {
    target_value = 60

    predefined_metric_specification {
      predefined_metric_type = terraform_data.late.output == "x" ? "ECSServiceAverageCPUUtilization" : "ECSServiceAverageMemoryUtilization"
    }
  }
}
