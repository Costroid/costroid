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

# The change doubles a report that a schedule starts. No service runs it.
resource "aws_ecs_task_definition" "report" {
  family                   = "report"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "2048"
  memory                   = "4096"
  container_definitions    = jsonencode([{ name = "report", image = "report", essential = true }])
}

# The usage file states what these run: On-Demand, on Spot, and beside a service.
resource "aws_ecs_task_definition" "nightly" {
  family                   = "nightly"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "4 vCPU"
  memory                   = "8 GB"
  container_definitions    = jsonencode([{ name = "nightly", image = "nightly", essential = true }])

  ephemeral_storage {
    size_in_gib = 120
  }

  runtime_platform {
    cpu_architecture = "ARM64"
  }
}

resource "aws_ecs_task_definition" "crawl" {
  family                   = "crawl"
  requires_compatibilities = ["EC2", "FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "256"
  memory                   = "512"
  container_definitions    = jsonencode([{ name = "crawl", image = "crawl", essential = true }])

  ephemeral_storage {
    size_in_gib = 30
  }
}

resource "aws_ecs_task_definition" "api" {
  family                   = "api"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "1024"
  memory                   = "2048"
  container_definitions    = jsonencode([{ name = "api", image = "api", essential = true }])
}

resource "aws_ecs_service" "api" {
  name            = "api"
  launch_type     = "FARGATE"
  desired_count   = 1
  task_definition = aws_ecs_task_definition.api.arn
}

# No launch type is named, and the size is what Fargate asks for.
resource "aws_ecs_task_definition" "windows" {
  family                = "windows"
  network_mode          = "awsvpc"
  cpu                   = "1024"
  memory                = "2048"
  container_definitions = jsonencode([{ name = "windows", image = "windows", essential = true }])

  runtime_platform {
    operating_system_family = "WINDOWS_SERVER_2022_CORE"
  }
}

# These run on instances: one says so, one states no size, and one shares its host's network.
resource "aws_ecs_task_definition" "agent" {
  family                   = "agent"
  requires_compatibilities = ["EC2"]
  network_mode             = "awsvpc"
  cpu                      = "256"
  memory                   = "512"
  container_definitions    = jsonencode([{ name = "agent", image = "agent", essential = true }])
}

resource "aws_ecs_task_definition" "sized_by_container" {
  family                = "sized"
  network_mode          = "awsvpc"
  container_definitions = jsonencode([{ name = "sized", image = "sized", essential = true, memory = 128 }])
}

resource "aws_ecs_task_definition" "collector" {
  family                = "collector"
  network_mode          = "host"
  container_definitions = jsonencode([{ name = "collector", image = "collector", essential = true, memory = 128 }])
}
