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

resource "aws_lambda_function" "app" {
  function_name = "app"
  role          = "arn:aws:iam::123456789012:role/app"
  image_uri     = "123456789012.dkr.ecr.eu-central-1.amazonaws.com/app:1"
  package_type  = "Image"
}

# A mapping without pollers of its own has no charge of its own.
resource "aws_lambda_event_source_mapping" "plain" {
  function_name    = aws_lambda_function.app.arn
  event_source_arn = "arn:aws:sqs:eu-central-1:123456789012:orders"
}

# Two pollers at least for a queue.
resource "aws_lambda_event_source_mapping" "queue" {
  function_name    = aws_lambda_function.app.arn
  event_source_arn = "arn:aws:sqs:eu-central-1:123456789012:orders"

  provisioned_poller_config {
    maximum_pollers = 10
  }
}

resource "aws_lambda_event_source_mapping" "busy_queue" {
  function_name    = aws_lambda_function.app.arn
  event_source_arn = "arn:aws:sqs:eu-central-1:123456789012:orders"

  provisioned_poller_config {
    minimum_pollers = 5
    maximum_pollers = 200
  }
}

# A unit is ten pollers for Kafka, so 25 of them are three units.
resource "aws_lambda_event_source_mapping" "kafka" {
  function_name     = aws_lambda_function.app.arn
  event_source_arn  = "arn:aws:kafka:eu-central-1:123456789012:cluster/orders/0f0f"
  topics            = ["orders"]
  starting_position = "LATEST"

  provisioned_poller_config {
    minimum_pollers   = 25
    maximum_pollers   = 100
    poller_group_name = "orders"
  }
}

resource "aws_lambda_event_source_mapping" "even_kafka" {
  function_name     = aws_lambda_function.app.arn
  event_source_arn  = "arn:aws:kafka:eu-central-1:123456789012:cluster/orders/0f0f"
  topics            = ["orders"]
  starting_position = "LATEST"

  provisioned_poller_config {
    minimum_pollers = 30
  }
}

resource "aws_lambda_event_source_mapping" "least_kafka" {
  function_name     = aws_lambda_function.app.arn
  event_source_arn  = "arn:aws:kafka:eu-central-1:123456789012:cluster/orders/0f0f"
  topics            = ["orders"]
  starting_position = "LATEST"

  provisioned_poller_config {
    maximum_pollers = 100
  }
}

# A cluster of your own, whose units the usage file states.
resource "aws_lambda_event_source_mapping" "own_kafka" {
  function_name     = aws_lambda_function.app.arn
  topics            = ["orders"]
  starting_position = "TRIM_HORIZON"

  provisioned_poller_config {
    minimum_pollers = 1
  }

  self_managed_event_source {
    endpoints = {
      KAFKA_BOOTSTRAP_SERVERS = "kafka.example.com:9092"
    }
  }

  source_access_configuration {
    type = "VPC_SUBNET"
    uri  = "subnet:subnet-0123456789abcdef0"
  }
}

# Add-ons have no charge, but one from another vendor can have one.
resource "aws_eks_addon" "dns" {
  cluster_name = "app"
  addon_name   = "coredns"
}

resource "aws_eks_addon" "vendor" {
  cluster_name = "app"
  addon_name   = "kubecost_kubecost"
}

resource "aws_eks_capability" "deploy" {
  cluster_name              = "app"
  capability_name           = "deploy"
  type                      = "ARGOCD"
  role_arn                  = "arn:aws:iam::123456789012:role/argocd"
  delete_propagation_policy = "RETAIN"
}

resource "aws_eks_capability" "controllers" {
  cluster_name              = "app"
  capability_name           = "controllers"
  type                      = "ACK"
  role_arn                  = "arn:aws:iam::123456789012:role/ack"
  delete_propagation_policy = "RETAIN"
}

resource "aws_eks_capability" "groups" {
  cluster_name              = "app"
  capability_name           = "groups"
  type                      = "KRO"
  role_arn                  = "arn:aws:iam::123456789012:role/kro"
  delete_propagation_policy = "RETAIN"
}

resource "aws_ecs_capacity_provider" "group" {
  name = "group"

  auto_scaling_group_provider {
    auto_scaling_group_arn = "arn:aws:autoscaling:eu-central-1:123456789012:autoScalingGroup:0f0f:autoScalingGroupName/app"
  }
}

# Managed instances carry a fee for each of them, which is named.
resource "aws_ecs_capacity_provider" "managed" {
  name    = "managed"
  cluster = "app"

  managed_instances_provider {
    infrastructure_role_arn = "arn:aws:iam::123456789012:role/ecs"

    instance_launch_template {
      ec2_instance_profile_arn = "arn:aws:iam::123456789012:instance-profile/ecs"

      network_configuration {
        subnets = ["subnet-0123456789abcdef0"]
      }
    }
  }
}
