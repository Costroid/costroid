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

resource "terraform_data" "scale" {
  input = 50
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
  desired_count = 4

  deployment_controller {
    type = "EXTERNAL"
  }
}

# The plan does not know its share.
resource "aws_ecs_task_set" "unknown" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  launch_type     = "FARGATE"

  scale {
    value = terraform_data.scale.output
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# It states no share, and AWS's pages do not say what that means.
resource "aws_ecs_task_set" "unstated" {
  service         = aws_ecs_service.web.id
  cluster         = "example"
  task_definition = aws_ecs_task_definition.web.arn
  launch_type     = "FARGATE"

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

# Its service is not in the plan.
resource "aws_ecs_task_set" "elsewhere" {
  service         = "ecs-svc/0000000000000000001"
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
