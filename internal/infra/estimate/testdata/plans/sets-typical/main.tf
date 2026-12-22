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

resource "aws_ecs_task_definition" "web" {
  family                   = "web"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "512"
  memory                   = "1024"
  container_definitions    = jsonencode([{ name = "web", image = "example/web:1" }])

  ephemeral_storage {
    size_in_gib = 50
  }

  runtime_platform {
    cpu_architecture = "ARM64"
  }
}

# Its task sets say what runs.
resource "aws_ecs_service" "web" {
  name          = "web"
  cluster       = "example"
  desired_count = 5

  deployment_controller {
    type = "EXTERNAL"
  }
}

# Three quarters of five tasks is four, as AWS rounds up.
resource "aws_ecs_task_set" "blue" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  launch_type     = "FARGATE"

  scale {
    value = 75
  }

  network_configuration {
    subnets          = ["subnet-00000000000000001"]
    assign_public_ip = true
  }
}

resource "aws_ecs_task_set" "green" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  launch_type     = "FARGATE"

  scale {
    value = 25
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# It has no tasks until it is scaled up.
resource "aws_ecs_task_set" "next" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  launch_type     = "FARGATE"

  scale {
    value = 0
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# It scales, so the usage file says how many tasks it runs.
resource "aws_ecs_task_set" "steady" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  launch_type     = "FARGATE"

  scale {
    value = 50
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# On the cluster's own instances.
resource "aws_ecs_task_set" "instances" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  launch_type     = "EC2"

  scale {
    value = 100
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# Its cluster's default is Fargate, which the usage file says.
resource "aws_ecs_task_set" "default" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn

  scale {
    value = 100
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# On Spot capacity alone.
resource "aws_ecs_task_set" "spot" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn

  scale {
    value = 100
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 1
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

resource "aws_ecs_task_definition" "reports" {
  family                   = "reports"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "2 vCPU"
  memory                   = "4 GB"
  container_definitions    = jsonencode([{ name = "reports", image = "example/reports:1" }])

  runtime_platform {
    operating_system_family = "WINDOWS_SERVER_2022_CORE"
  }
}

resource "aws_ecs_task_set" "reports" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.reports.arn
  launch_type     = "FARGATE"

  scale {
    value = 21
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

resource "aws_ecs_task_definition" "worker" {
  family                   = "worker"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = ".5 vCPU"
  memory                   = "1GB"
  container_definitions    = jsonencode([{ name = "worker", image = "example/worker:1" }])
}

# The usage file says how many of its tasks are not on Spot capacity.
resource "aws_ecs_task_set" "worker" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.worker.arn

  scale {
    value = 100
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 3
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

resource "aws_ecs_task_definition" "small" {
  family                   = "small"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "0.25 vCPU"
  memory                   = "0.5 GB"
  container_definitions    = jsonencode([{ name = "small", image = "example/small:1" }])

  ephemeral_storage {
    size_in_gib = 21
  }
}

resource "aws_ecs_task_set" "small" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.small.arn

  scale {
    value = 20
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# Its cluster's default is not in the plan, and the usage file is silent.
resource "aws_ecs_task_set" "undecided" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.small.arn

  scale {
    value = 100
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}
