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

# The instance states no more than its template, which holds the type, both
# volumes, the monitoring and the public address.
resource "aws_launch_template" "whole" {
  name          = "whole"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
      volume_type = "gp3"
    }
  }

  block_device_mappings {
    device_name = "/dev/xvdb"
    ebs {
      volume_size = 100
      volume_type = "gp3"
      iops        = 4000
      throughput  = 250
    }
  }

  monitoring {
    enabled = true
  }

  network_interfaces {
    associate_public_ip_address = true
  }
}

resource "aws_instance" "whole" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = aws_launch_template.whole.id
  }
}

# What the instance states takes the place of the template's: the type, the
# root volume and /dev/xvdb. /dev/xvdc is still the template's.
resource "aws_launch_template" "own" {
  name          = "own"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
      volume_type = "gp3"
    }
  }

  block_device_mappings {
    device_name = "/dev/xvdb"
    ebs {
      volume_size = 100
      volume_type = "gp3"
    }
  }

  block_device_mappings {
    device_name = "/dev/xvdc"
    ebs {
      volume_size = 50
      volume_type = "io2"
      iops        = 1000
    }
  }

  network_interfaces {
    associate_public_ip_address = false
  }
}

resource "aws_instance" "own" {
  availability_zone = "eu-central-1a"
  instance_type     = "c7i.large"

  root_block_device {
    volume_type = "gp3"
    volume_size = 30
  }
  ebs_block_device {
    device_name = "/dev/xvdb"
    volume_type = "gp2"
    volume_size = 200
  }

  launch_template {
    name = aws_launch_template.own.name
  }
}

# The template maps no root volume, so it is the image's and has no price.
resource "aws_launch_template" "data" {
  name          = "data"
  image_id      = "ami-00000000000000000"
  instance_type = "t3.medium"

  block_device_mappings {
    device_name = "/dev/xvdb"
    ebs {
      volume_size = 100
      volume_type = "gp3"
    }
  }

  credit_specification {
    cpu_credits = "standard"
  }

  network_interfaces {
    associate_public_ip_address = false
  }
}

resource "aws_instance" "data" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = aws_launch_template.data.id
  }
}

resource "aws_autoscaling_group" "data" {
  availability_zones = ["eu-central-1a"]
  min_size           = 2
  max_size           = 2
  desired_capacity   = 2

  launch_template {
    id = aws_launch_template.data.id
  }
}

resource "aws_eks_node_group" "data" {
  cluster_name  = "shop"
  node_role_arn = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids    = [aws_subnet.a.id]

  launch_template {
    id      = aws_launch_template.data.id
    version = aws_launch_template.data.latest_version
  }
  scaling_config {
    desired_size = 2
    max_size     = 2
    min_size     = 2
  }
}

resource "aws_vpc" "shop" {
  cidr_block = "10.0.0.0/16"
}

resource "aws_subnet" "a" {
  vpc_id            = aws_vpc.shop.id
  availability_zone = "eu-central-1a"
  cidr_block        = "10.0.0.0/24"
}

# The template states neither a type nor a volume.
resource "aws_launch_template" "bare" {
  name     = "bare"
  image_id = "ami-00000000000000000"
}

resource "aws_instance" "bare" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = aws_launch_template.bare.id
  }
}

# The plan does not hold this template.
resource "aws_instance" "elsewhere" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = "lt-00000000000000009"
  }
}

# The type is known after apply.
resource "terraform_data" "late" {
  input = "m7i.large"
}

resource "aws_launch_template" "late" {
  name          = "late"
  image_id      = "ami-00000000000000000"
  instance_type = terraform_data.late.output

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
      volume_type = "gp3"
    }
  }
}

resource "aws_instance" "late" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = aws_launch_template.late.id
  }
}

# An older type and a gp2 volume, which the instance takes from its template.
resource "aws_launch_template" "older" {
  name          = "older"
  image_id      = "ami-00000000000000000"
  instance_type = "m4.large"

  block_device_mappings {
    device_name = "/dev/xvdb"
    ebs {
      volume_size = 1000
      volume_type = "gp2"
    }
  }

  network_interfaces {
    associate_public_ip_address = false
  }
}

resource "aws_instance" "older" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = aws_launch_template.older.id
  }
}
