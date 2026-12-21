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

# Arm, with sizes in vCPU and GB, a public address for each task and more
# storage than comes at no charge.
resource "aws_ecs_task_definition" "api" {
  family                   = "api"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "1 vCPU"
  memory                   = "3 GB"
  container_definitions    = jsonencode([{ name = "api", image = "example/api:1" }])

  runtime_platform {
    cpu_architecture        = "ARM64"
    operating_system_family = "LINUX"
  }

  ephemeral_storage {
    size_in_gib = 21
  }
}

resource "aws_ecs_service" "api" {
  name            = "api"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.api.arn
  desired_count   = 3

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    weight            = 1
  }

  network_configuration {
    subnets          = ["subnet-00000000000000001"]
    assign_public_ip = true
  }
}

resource "aws_ecs_task_definition" "reports" {
  family                   = "reports"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "2048"
  memory                   = "4096"
  container_definitions    = jsonencode([{ name = "reports", image = "example/reports:1" }])

  runtime_platform {
    operating_system_family = "WINDOWS_SERVER_2022_CORE"
  }
}

resource "aws_ecs_service" "reports" {
  name            = "reports"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.reports.arn
  launch_type     = "FARGATE"
  desired_count   = 1

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# It scales, so the usage file says how many tasks it runs on average.
resource "aws_ecs_task_definition" "worker" {
  family                   = "worker"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = ".5 vCPU"
  memory                   = "1GB"
  container_definitions    = jsonencode([{ name = "worker", image = "example/worker:1" }])

  runtime_platform {
    cpu_architecture = "X86_64"
  }
}

resource "aws_ecs_service" "worker" {
  name            = "worker"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.worker.arn
  launch_type     = "FARGATE"
  desired_count   = 1

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# Part On-Demand and part Spot: the usage file says how many are On-Demand.
resource "aws_ecs_task_definition" "batch" {
  family                   = "batch"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "0.25 vCPU"
  memory                   = "0.5 GB"
  container_definitions    = jsonencode([{ name = "batch", image = "example/batch:1" }])
}

resource "aws_ecs_service" "batch" {
  name            = "batch"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.batch.arn
  desired_count   = 6

  capacity_provider_strategy {
    capacity_provider = "FARGATE"
    base              = 2
  }

  capacity_provider_strategy {
    capacity_provider = "FARGATE_SPOT"
    weight            = 1
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# Its cluster's default is Fargate, which the usage file says.
resource "aws_ecs_service" "admin" {
  name            = "admin"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.batch.arn
  desired_count   = 1

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

resource "aws_ecs_task_definition" "agent" {
  family                = "agent"
  cpu                   = "256"
  memory                = "512"
  container_definitions = jsonencode([{ name = "agent", image = "example/agent:1" }])
}

# On the cluster's own instances.
resource "aws_ecs_service" "agent" {
  name            = "agent"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.agent.arn
  launch_type     = "EC2"
  desired_count   = 2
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
