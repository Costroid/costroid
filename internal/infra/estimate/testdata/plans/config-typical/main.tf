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
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.0.0/24"
  availability_zone = "eu-central-1a"
}

# A root volume and two more, each on three instances. Detailed monitoring is
# on, as it is when a configuration does not mention it.
resource "aws_launch_configuration" "web" {
  name_prefix                 = "web-"
  image_id                    = "ami-00000000000000000"
  instance_type               = "m7i.large"
  associate_public_ip_address = true

  root_block_device {
    volume_type = "gp3"
    volume_size = 30
    iops        = 4000
    throughput  = 200
  }

  ebs_block_device {
    device_name = "/dev/xvdb"
    volume_type = "gp3"
    volume_size = 200
    iops        = 5000
    throughput  = 300
  }

  ebs_block_device {
    device_name = "/dev/xvdc"
    volume_type = "st1"
    volume_size = 500
  }
}

resource "aws_autoscaling_group" "web" {
  name                 = "web"
  min_size             = 3
  max_size             = 3
  desired_capacity     = 3
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = aws_launch_configuration.web.name
}

# Named by its id. A burstable instance a configuration starts is in standard
# mode, so it bills no CPU credits.
resource "aws_launch_configuration" "burst" {
  name              = "burst"
  image_id          = "ami-00000000000000000"
  instance_type     = "t3.medium"
  enable_monitoring = false

  root_block_device {
    volume_type = "io2"
    volume_size = 100
    iops        = 70000
  }

  ebs_block_device {
    device_name = "/dev/xvdb"
    volume_type = "io2"
    volume_size = 100
    iops        = 66000
  }
}

resource "aws_autoscaling_group" "burst" {
  name                 = "burst"
  min_size             = 2
  max_size             = 2
  desired_capacity     = 2
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = aws_launch_configuration.burst.id
}

# Spot instances are not priced, and their volumes are.
resource "aws_launch_configuration" "spot" {
  name                        = "spot"
  image_id                    = "ami-00000000000000000"
  instance_type               = "m7i.large"
  spot_price                  = "0.05"
  enable_monitoring           = false
  associate_public_ip_address = false

  root_block_device {
    volume_type = "io1"
    volume_size = 50
    iops        = 1000
  }

  ebs_block_device {
    device_name = "/dev/xvdb"
    volume_type = "io1"
    volume_size = 60
    iops        = 1200
  }
}

resource "aws_autoscaling_group" "spot" {
  name                 = "spot"
  min_size             = 2
  max_size             = 2
  desired_capacity     = 2
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = aws_launch_configuration.spot.name
}

resource "aws_launch_configuration" "dedicated" {
  name              = "dedicated"
  image_id          = "ami-00000000000000000"
  instance_type     = "m7i.large"
  placement_tenancy = "dedicated"
  enable_monitoring = false

  root_block_device {
    volume_type = "standard"
    volume_size = 20
  }

  ebs_block_device {
    device_name = "/dev/xvdb"
    volume_type = "gp3"
    volume_size = 40
    iops        = 3000
    throughput  = 125
  }

  # A device the AMI maps and the group leaves out: no volume.
  ebs_block_device {
    device_name = "/dev/xvdc"
    no_device   = true
  }
}

resource "aws_autoscaling_group" "dedicated" {
  name                 = "dedicated"
  min_size             = 2
  max_size             = 2
  desired_capacity     = 2
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = aws_launch_configuration.dedicated.name
}
