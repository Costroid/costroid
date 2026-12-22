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

resource "aws_ecs_task_definition" "app" {
  family                   = "app"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 512
  memory                   = 1024
  container_definitions    = jsonencode([{ name = "app", image = "app", essential = true }])

  ephemeral_storage {
    size_in_gib = 30
  }
}

# Two tasks of the base and a quarter of the other seven, rounded up, are On-Demand: four and five.
resource "aws_ecs_service" "split" {
  name            = "split"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 9

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
    base              = 2
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 3
  }

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# The base is of Spot: three, and half of the other six each.
resource "aws_ecs_service" "spot_base" {
  name            = "spot_base"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 9

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 1
    base              = 3
  }

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# The base is larger than the service.
resource "aws_ecs_service" "small" {
  name            = "small"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 2

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
    base              = 4
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 1
  }

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# No task past the base runs On-Demand.
resource "aws_ecs_service" "base_alone" {
  name            = "base_alone"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 5

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 0
    base              = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 1
  }

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# Spot tasks alone.
resource "aws_ecs_service" "spot" {
  name            = "spot"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 3

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 1
  }

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = false
  }
}

# The usage file states the tasks of a service that scales.
resource "aws_ecs_service" "stated" {
  name            = "stated"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 1

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 1
  }

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# It states the On-Demand tasks alone.
resource "aws_ecs_service" "half_stated" {
  name            = "half_stated"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 1

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 1
  }

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# A provider of the cluster takes a share the estimate does not count.
resource "aws_ecs_service" "own_instances" {
  name            = "own_instances"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 6

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 1
  }

  capacity_provider_strategy {
    capacity_provider = "ec2"
    weight            = 1
  }

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# The cluster decides, and the usage file says Spot.
resource "aws_ecs_service" "cluster_default" {
  name            = "cluster_default"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 2

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# The cluster decides, and the usage file says On-Demand.
resource "aws_ecs_service" "cluster_own" {
  name            = "cluster_own"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 3

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# Every task past the base of Spot is On-Demand.
resource "aws_ecs_service" "one_weight" {
  name            = "one_weight"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 4

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 0
    base              = 1
  }

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# Both providers have a base alone.
resource "aws_ecs_service" "no_weight" {
  name            = "no_weight"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 3

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 0
    base              = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 0
    base              = 2
  }

  network_configuration {
    subnets          = ["subnet-0123456789abcdef0"]
    assign_public_ip = true
  }
}

# Half of the ten tasks, split by weight: one On-Demand and four of Spot.
resource "aws_ecs_service" "sets" {
  name          = "sets"
  cluster       = "main"
  desired_count = 10

  deployment_controller {
    type = "EXTERNAL"
  }
}

resource "aws_ecs_task_set" "blue" {
  service         = aws_ecs_service.sets.id
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 4
  }

  scale {
    value = 50
  }

  network_configuration {
    subnets = ["subnet-0123456789abcdef0"]
  }
}

# Eight of the ten tasks: one and two of the base, and a quarter of the other
# five, rounded up, On-Demand.
resource "aws_ecs_task_set" "green" {
  service         = aws_ecs_service.sets.id
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
    base              = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 3
    base              = 2
  }

  scale {
    value = 75
  }

  network_configuration {
    subnets = ["subnet-0123456789abcdef0"]
  }
}

# The cluster decides, and the usage file says Spot.
resource "aws_ecs_task_set" "default" {
  service         = aws_ecs_service.sets.id
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn

  scale {
    value = 20
  }

  network_configuration {
    subnets = ["subnet-0123456789abcdef0"]
  }
}

resource "terraform_data" "weight" {}

resource "aws_ecs_service" "weight" {
  name            = "weight"
  cluster         = "main"
  task_definition = aws_ecs_task_definition.app.arn
  desired_count   = 4

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = length(terraform_data.weight.id)
  }

  network_configuration {
    subnets = ["subnet-0123456789abcdef0"]
  }
}
