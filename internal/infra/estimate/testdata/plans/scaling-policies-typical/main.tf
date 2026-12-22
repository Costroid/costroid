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

# AWS makes two alarms for it.
resource "aws_autoscaling_policy" "cpu" {
  name                   = "cpu"
  autoscaling_group_name = "workers"
  policy_type            = "TargetTrackingScaling"

  target_tracking_configuration {
    target_value = 60

    predefined_metric_specification {
      predefined_metric_type = "ASGAverageCPUUtilization"
    }
  }
}

# A metric read every ten seconds has high-resolution alarms.
resource "aws_autoscaling_policy" "queue" {
  name                   = "queue"
  autoscaling_group_name = "workers"
  policy_type            = "TargetTrackingScaling"

  target_tracking_configuration {
    target_value = 60

    customized_metric_specification {
      metric_name = "QueueDepth"
      namespace   = "Example"
      statistic   = "Average"
      period      = 10
    }
  }
}

resource "aws_autoscaling_policy" "minute" {
  name                   = "minute"
  autoscaling_group_name = "workers"
  policy_type            = "TargetTrackingScaling"

  target_tracking_configuration {
    target_value = 60

    customized_metric_specification {
      metric_name = "QueueDepth"
      namespace   = "Example"
      statistic   = "Average"
      period      = 60
    }
  }
}

# It never scales in, and AWS does not say how many alarms that takes.
resource "aws_autoscaling_policy" "out_only" {
  name                   = "out-only"
  autoscaling_group_name = "workers"
  policy_type            = "TargetTrackingScaling"

  target_tracking_configuration {
    target_value     = 60
    disable_scale_in = true

    predefined_metric_specification {
      predefined_metric_type = "ASGAverageCPUUtilization"
    }
  }
}

# The usage file states the metrics its alarms read.
resource "aws_autoscaling_policy" "backlog" {
  name                   = "backlog"
  autoscaling_group_name = "workers"
  policy_type            = "TargetTrackingScaling"

  target_tracking_configuration {
    target_value = 60

    customized_metric_specification {
      metrics {
        id         = "backlog"
        expression = "queue / running"
      }

      metrics {
        id          = "queue"
        return_data = false

        metric_stat {
          stat = "Sum"

          metric {
            metric_name = "QueueDepth"
            namespace   = "Example"
          }
        }
      }

      metrics {
        id          = "running"
        return_data = false

        metric_stat {
          stat = "Average"

          metric {
            metric_name = "Running"
            namespace   = "Example"
          }
        }
      }
    }
  }
}

resource "aws_autoscaling_policy" "uncounted" {
  name                   = "uncounted"
  autoscaling_group_name = "workers"
  policy_type            = "TargetTrackingScaling"

  target_tracking_configuration {
    target_value = 60

    customized_metric_specification {
      metrics {
        id         = "backlog"
        expression = "queue / running"
      }

      metrics {
        id          = "queue"
        return_data = false

        metric_stat {
          stat = "Sum"

          metric {
            metric_name = "QueueDepth"
            namespace   = "Example"
          }
        }
      }

      metrics {
        id          = "running"
        return_data = false

        metric_stat {
          stat = "Average"

          metric {
            metric_name = "Running"
            namespace   = "Example"
          }
        }
      }
    }
  }
}

# Its alarm is a resource of its own.
resource "aws_autoscaling_policy" "step" {
  name                   = "step"
  autoscaling_group_name = "workers"
  adjustment_type        = "ChangeInCapacity"
  scaling_adjustment     = 1
}

resource "aws_appautoscaling_policy" "step" {
  name               = "step"
  resource_id        = "service/shop/web"
  scalable_dimension = "ecs:service:DesiredCount"
  service_namespace  = "ecs"

  step_scaling_policy_configuration {
    adjustment_type = "ChangeInCapacity"
    cooldown        = 60

    step_adjustment {
      metric_interval_lower_bound = 0
      scaling_adjustment          = 1
    }
  }
}

resource "aws_appautoscaling_policy" "web" {
  name               = "web"
  policy_type        = "TargetTrackingScaling"
  resource_id        = "service/shop/web"
  scalable_dimension = "ecs:service:DesiredCount"
  service_namespace  = "ecs"

  target_tracking_scaling_policy_configuration {
    target_value = 60

    predefined_metric_specification {
      predefined_metric_type = "ECSServiceAverageCPUUtilization"
    }
  }
}

resource "aws_appautoscaling_policy" "fast" {
  name               = "fast"
  policy_type        = "TargetTrackingScaling"
  resource_id        = "service/shop/web"
  scalable_dimension = "ecs:service:DesiredCount"
  service_namespace  = "ecs"

  target_tracking_scaling_policy_configuration {
    target_value = 60

    predefined_metric_specification {
      predefined_metric_type = "ECSServiceAverageCPUUtilizationHighResolution"
    }
  }
}

# AWS's guide names two alarms, and up to four.
resource "aws_appautoscaling_policy" "table" {
  name               = "table"
  policy_type        = "TargetTrackingScaling"
  resource_id        = "table/orders"
  scalable_dimension = "dynamodb:table:ReadCapacityUnits"
  service_namespace  = "dynamodb"

  target_tracking_scaling_policy_configuration {
    target_value = 60

    predefined_metric_specification {
      predefined_metric_type = "DynamoDBReadCapacityUtilization"
    }
  }
}

resource "aws_appautoscaling_policy" "counted" {
  name               = "counted"
  policy_type        = "TargetTrackingScaling"
  resource_id        = "table/orders"
  scalable_dimension = "dynamodb:table:ReadCapacityUnits"
  service_namespace  = "dynamodb"

  target_tracking_scaling_policy_configuration {
    target_value = 60

    predefined_metric_specification {
      predefined_metric_type = "DynamoDBReadCapacityUtilization"
    }
  }
}

resource "aws_appautoscaling_policy" "jobs" {
  name               = "jobs"
  policy_type        = "TargetTrackingScaling"
  resource_id        = "service/shop/web"
  scalable_dimension = "ecs:service:DesiredCount"
  service_namespace  = "ecs"

  target_tracking_scaling_policy_configuration {
    target_value = 60

    customized_metric_specification {
      metric_name = "QueueDepth"
      namespace   = "Example"
      statistic   = "Average"
    }
  }
}

resource "aws_appautoscaling_policy" "backlog" {
  name               = "backlog"
  policy_type        = "TargetTrackingScaling"
  resource_id        = "service/shop/web"
  scalable_dimension = "ecs:service:DesiredCount"
  service_namespace  = "ecs"

  target_tracking_scaling_policy_configuration {
    target_value = 60

    customized_metric_specification {
      metrics {
        id         = "backlog"
        expression = "queue / running"
      }

      metrics {
        id          = "queue"
        return_data = false

        metric_stat {
          stat = "Sum"

          metric {
            metric_name = "QueueDepth"
            namespace   = "Example"
          }
        }
      }

      metrics {
        id          = "running"
        return_data = false

        metric_stat {
          stat = "Average"

          metric {
            metric_name = "Running"
            namespace   = "Example"
          }
        }
      }
    }
  }
}

# Switched off: AWS does not state whether its alarms stay.
resource "aws_autoscaling_policy" "off" {
  name                   = "off"
  autoscaling_group_name = "workers"
  policy_type            = "TargetTrackingScaling"
  enabled                = false

  target_tracking_configuration {
    target_value = 60

    predefined_metric_specification {
      predefined_metric_type = "ASGAverageCPUUtilization"
    }
  }
}
