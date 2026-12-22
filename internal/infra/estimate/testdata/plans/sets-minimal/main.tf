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
}

# Its task sets say what runs.
resource "aws_ecs_service" "web" {
  name          = "web"
  cluster       = "example"
  desired_count = 2

  deployment_controller {
    type = "EXTERNAL"
  }
}

resource "aws_ecs_task_set" "web" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  launch_type     = "FARGATE"

  scale {
    value = 100
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}
