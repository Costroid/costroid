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
resource "aws_subnet" "app" {
  count             = 2
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.${count.index}.0/24"
  availability_zone = ["eu-central-1a", "eu-central-1b"][count.index]
}

# No desired capacity and no usage: the group runs its minimum size. The
# template leaves the volume's type to the AMI, so the volume is not priced.
resource "aws_launch_template" "auto" {
  name_prefix   = "auto-"
  image_id      = "ami-00000000000000000"
  instance_type = "t3.medium"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
    }
  }

  monitoring {
    enabled = true
  }

  network_interfaces {
    associate_public_ip_address = true
  }
}

resource "aws_autoscaling_group" "auto" {
  name                = "auto"
  min_size            = 2
  max_size            = 8
  vpc_zone_identifier = aws_subnet.app[*].id

  launch_template {
    id = aws_launch_template.auto.id
  }
}

# Spot instances: their hours are not priced, their volumes are.
resource "aws_launch_template" "spot" {
  name_prefix   = "spot-"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  instance_market_options {
    market_type = "spot"
  }

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 40
      volume_type = "gp3"
    }
  }

  block_device_mappings {
    device_name = "/dev/xvdb"
    ebs {
      volume_size = 200
      volume_type = "st1"
    }
  }
}

resource "aws_autoscaling_group" "spot" {
  name                = "spot"
  min_size            = 3
  max_size            = 3
  desired_capacity    = 3
  vpc_zone_identifier = aws_subnet.app[*].id

  launch_template {
    id = aws_launch_template.spot.id
  }
}

resource "aws_launch_template" "mixed" {
  name_prefix = "mixed-"
  image_id    = "ami-00000000000000000"
}

resource "aws_autoscaling_group" "mixed" {
  name                = "mixed"
  min_size            = 2
  max_size            = 4
  vpc_zone_identifier = aws_subnet.app[*].id

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.mixed.id
      }
      override {
        instance_type = "m7i.large"
      }
      override {
        instance_type = "c7i.large"
      }
    }
  }
}

# A template named by an id the plan does not hold.
resource "aws_autoscaling_group" "elsewhere" {
  name                = "elsewhere"
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  availability_zones  = ["eu-central-1a"]

  launch_template {
    id = "lt-00000000000000000"
  }
}

resource "aws_launch_template" "unused" {
  name_prefix   = "unused-"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"
}
