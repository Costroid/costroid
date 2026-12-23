variable "name" {
  type = string
}

variable "log_group_class" {
  type    = string
  default = null
}

variable "architectures" {
  type    = list(string)
  default = null
}

variable "instances" {
  type    = number
  default = 0
}

locals {
  template = aws_launch_template.this.id
}

resource "aws_cloudwatch_log_group" "this" {
  name            = "/service/${var.name}"
  log_group_class = var.log_group_class
}

resource "aws_lambda_function" "this" {
  function_name = var.name
  role          = "arn:aws:iam::000000000000:role/service"
  filename      = "service.zip"
  handler       = "index.handler"
  runtime       = "nodejs24.x"
  architectures = var.architectures
}

resource "aws_launch_template" "this" {
  name_prefix   = var.name
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"
}

resource "aws_autoscaling_group" "this" {
  name                = var.name
  min_size            = var.instances
  max_size            = 9
  desired_capacity    = var.instances
  vpc_zone_identifier = ["subnet-00000000000000000"]

  dynamic "launch_template" {
    for_each = [1]
    content {
      id      = local.template
      version = "$Latest"
    }
  }
}
