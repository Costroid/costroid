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

# Its task definition is made outside the plan.
resource "aws_ecs_service" "elsewhere" {
  name            = "elsewhere"
  cluster         = "example"
  task_definition = "elsewhere:7"
  launch_type     = "FARGATE"
  desired_count   = 2

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

resource "terraform_data" "count" {
  input = 3
}

resource "aws_ecs_task_definition" "web" {
  family                   = "web"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "256"
  memory                   = "512"
  container_definitions    = jsonencode([{ name = "web", image = "example/web:1" }])
}

# The plan does not know how many tasks it runs.
resource "aws_ecs_service" "scaled" {
  name            = "scaled"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  launch_type     = "FARGATE"
  desired_count   = terraform_data.count.output

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# It names no launch type, and the usage file does not say.
resource "aws_ecs_service" "default" {
  name            = "default"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  desired_count   = 2
}

resource "aws_ecs_service" "spot" {
  name            = "spot"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  desired_count   = 2

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 1
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# On the cluster's own instances, through its capacity provider.
resource "aws_ecs_service" "pool" {
  name            = "pool"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  desired_count   = 2

  capacity_provider_strategy {
    capacity_provider = "example-pool"
    weight            = 1
  }
}

# Stopped: no task runs, and a volume waits for each.
resource "aws_ecs_service" "stopped" {
  name            = "stopped"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  launch_type     = "FARGATE"
  desired_count   = 0

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }

  volume_configuration {
    name = "data"
    managed_ebs_volume {
      role_arn   = "arn:aws:iam::000000000000:role/volumes"
      size_in_gb = 20
    }
  }
}

resource "aws_eks_fargate_profile" "jobs" {
  cluster_name           = "example"
  fargate_profile_name   = "jobs"
  pod_execution_role_arn = "arn:aws:iam::000000000000:role/pods"
  subnet_ids             = ["subnet-00000000000000001"]

  selector {
    namespace = "jobs"
  }
}
