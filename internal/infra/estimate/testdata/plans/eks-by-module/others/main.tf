variable "service" {
  type = any
}

variable "vpn" {
  type = any
}

locals {
  service = var.service
  vpn     = var.vpn
}

resource "aws_ecs_task_definition" "this" {
  family                   = "web"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  container_definitions    = jsonencode([{ name = "web", image = "example" }])
}

resource "aws_ecs_service" "this" {
  name            = "web"
  cluster         = "example"
  task_definition = aws_ecs_task_definition.this.arn
  desired_count   = 2
  launch_type     = try(local.service.launch_type, null)

  dynamic "capacity_provider_strategy" {
    for_each = local.service.providers

    content {
      capacity_provider = capacity_provider_strategy.key
      weight            = capacity_provider_strategy.value
    }
  }

  network_configuration {
    subnets = ["subnet-00000000000000001"]
  }
}

resource "aws_vpn_connection" "this" {
  customer_gateway_id = "cgw-00000000000000001"
  transit_gateway_id  = "tgw-00000000000000001"
  type                = "ipsec.1"
  enable_acceleration = try(local.vpn.accelerated, null)
}
