terraform {
  required_providers {
    aws = { source = "hashicorp/aws" }
  }
}
provider "aws" {
  region                      = "eu-central-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
}
resource "aws_launch_template" "web" {
  name          = "web"
  image_id      = "ami-1"
  instance_type = "m7i.large"
  block_device_mappings {
    device_name = "/dev/sdf"
    ebs {
      volume_size           = 100
      volume_type           = "gp3"
      delete_on_termination = false
    }
  }
}
resource "aws_autoscaling_group" "shrinks" {
  name               = "shrinks"
  availability_zones = ["eu-central-1a"]
  min_size           = 1
  max_size           = 1
  desired_capacity   = 1
  launch_template {
    id      = aws_launch_template.web.id
    version = aws_launch_template.web.latest_version
  }
}
