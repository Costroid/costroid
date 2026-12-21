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

resource "aws_subnet" "edge" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.64.0/24"
  availability_zone = "eu-central-1-ist-1a"
}

# Three instances, each with a 100 GiB gp3 volume above both baselines.
resource "aws_launch_template" "web" {
  name_prefix   = "web-"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 100
      volume_type = "gp3"
      iops        = 6000
      throughput  = 250
    }
  }
}

resource "aws_autoscaling_group" "web" {
  name                = "web"
  min_size            = 2
  max_size            = 6
  desired_capacity    = 3
  vpc_zone_identifier = aws_subnet.app[*].id

  launch_template {
    id      = aws_launch_template.web.id
    version = "$Latest"
  }
}

# Named by its template's name, sized by a scaling policy: the usage file
# gives the instances it runs on average.
resource "aws_launch_template" "batch" {
  name          = "batch"
  image_id      = "ami-00000000000000000"
  instance_type = "c7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 50
      volume_type = "io2"
      iops        = 40000
    }
  }
}

resource "aws_autoscaling_group" "batch" {
  name                = "batch"
  min_size            = 0
  max_size            = 10
  vpc_zone_identifier = aws_subnet.app[*].id

  launch_template {
    name = aws_launch_template.batch.name
  }
}

# A Windows AMI, which the usage file names.
resource "aws_launch_template" "reports" {
  name_prefix   = "reports-"
  image_id      = "ami-00000000000000001"
  instance_type = "c7i.large"

  block_device_mappings {
    device_name = "/dev/sda1"
    ebs {
      volume_size = 60
      volume_type = "gp2"
    }
  }
}

resource "aws_autoscaling_group" "reports" {
  name                = "reports"
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  vpc_zone_identifier = aws_subnet.app[*].id

  launch_template {
    id = aws_launch_template.reports.id
  }
}

# On a subnet in Istanbul: priced from the Local Zone's prices.
resource "aws_launch_template" "edge" {
  name_prefix   = "edge-"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 30
      volume_type = "gp3"
    }
  }

  network_interfaces {
    associate_public_ip_address = false
  }
}

resource "aws_autoscaling_group" "edge" {
  name                = "edge"
  min_size            = 2
  max_size            = 2
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.edge.id]

  launch_template {
    id = aws_launch_template.edge.id
  }
}
