variable "type" {
  type = string
}

variable "subnet_id" {
  type = string
}

resource "aws_launch_template" "own" {
  image_id      = "ami-00000000000000000"
  instance_type = var.type

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 10
      volume_type = "gp3"
    }
  }
}

resource "aws_autoscaling_group" "own" {
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  vpc_zone_identifier = [var.subnet_id]

  launch_template {
    id = aws_launch_template.own.id
  }
}
