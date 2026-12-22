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

locals {
  groups = {
    api  = { type = "m7i.large", size = 2 }
    jobs = { type = "c7i.large", size = 3 }
  }
}

resource "aws_subnet" "app" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.0.0/24"
  availability_zone = "eu-central-1a"
}

# Each group's template has the group's own key.
resource "aws_launch_template" "group" {
  for_each      = local.groups
  name_prefix   = "${each.key}-"
  image_id      = "ami-00000000000000000"
  instance_type = each.value.type

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
      volume_type = "gp3"
    }
  }

  network_interfaces {
    associate_public_ip_address = false
  }
}

resource "aws_autoscaling_group" "group" {
  for_each            = local.groups
  name                = each.key
  min_size            = each.value.size
  max_size            = each.value.size
  desired_capacity    = each.value.size
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.group[each.key].id
  }
}

resource "aws_launch_configuration" "old" {
  count             = 2
  name              = "old-${count.index}"
  image_id          = "ami-00000000000000000"
  instance_type     = ["m7i.large", "c7i.large"][count.index]
  enable_monitoring = false
}

resource "aws_autoscaling_group" "old" {
  count                = 2
  name                 = "old-${count.index}"
  min_size             = 1
  max_size             = 1
  desired_capacity     = 1
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = aws_launch_configuration.old[count.index].name
}

# Picked by a value, which the plan does not state as a key: not priced.
resource "aws_autoscaling_group" "renamed" {
  for_each            = { blue = "api" }
  name                = each.key
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.group[each.value].id
  }
}

# Each instance of the module has a template of its own, which its group
# names with no key.
module "pool" {
  source    = "./pool"
  for_each  = { small = "m7i.large", other = "c7i.large" }
  type      = each.value
  subnet_id = aws_subnet.app.id
}
