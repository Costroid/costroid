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

# The image is invented: a root of 20 GB of gp3, 500 GB of gp3 with 6,000 IOPS
# and 250 MB/s on /dev/sdf, and 200 GB of st1 on /dev/sdg.
data "aws_ami" "app" {
  most_recent = true
  owners      = ["self"]

  filter {
    name   = "name"
    values = ["app-*"]
  }
}

# Each device keeps what the template leaves out: the root its type, /dev/sdf
# its type, its IOPS and its throughput, /dev/sdg its type and its size.
resource "aws_launch_template" "larger" {
  name          = "larger"
  image_id      = data.aws_ami.app.id
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 40
    }
  }

  block_device_mappings {
    device_name = "/dev/sdf"
    ebs {
      volume_size = 600
    }
  }

  block_device_mappings {
    device_name = "/dev/sdg"
    ebs {
      delete_on_termination = true
    }
  }
}

resource "aws_instance" "larger" {
  launch_template {
    id = aws_launch_template.larger.id
  }
}

resource "aws_autoscaling_group" "larger" {
  max_size           = 2
  min_size           = 2
  availability_zones = ["eu-central-1a"]

  launch_template {
    id      = aws_launch_template.larger.id
    version = aws_launch_template.larger.latest_version
  }
}

resource "aws_ec2_fleet" "larger" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.larger.id
      version            = aws_launch_template.larger.latest_version
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 2
  }
}

resource "aws_spot_fleet_request" "larger" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 2

  launch_template_config {
    launch_template_specification {
      id      = aws_launch_template.larger.id
      version = aws_launch_template.larger.latest_version
    }
  }
}

resource "aws_eks_node_group" "larger" {
  cluster_name  = "shop"
  node_role_arn = "arn:aws:iam::123456789012:role/nodes"
  subnet_ids    = ["subnet-00000000000000000"]

  scaling_config {
    desired_size = 2
    max_size     = 2
    min_size     = 2
  }

  launch_template {
    id      = aws_launch_template.larger.id
    version = aws_launch_template.larger.latest_version
  }
}

resource "aws_batch_compute_environment" "larger" {
  type = "MANAGED"

  compute_resources {
    type               = "EC2"
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    instance_type      = ["m7i.large"]
    min_vcpus          = 4
    max_vcpus          = 16
    security_group_ids = ["sg-00000000000000000"]
    subnets            = ["subnet-00000000000000000"]

    launch_template {
      launch_template_id = aws_launch_template.larger.id
    }
  }
}

# The root is a gp2 of the image's size. /dev/sdf keeps the image's IOPS, as its
# type is the same, and /dev/sdg has what gp3 includes. The image has no
# /dev/sdh, so nothing states what that one is.
resource "aws_launch_template" "typed" {
  name          = "typed"
  image_id      = data.aws_ami.app.id
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_type = "gp2"
    }
  }

  block_device_mappings {
    device_name = "/dev/sdf"
    ebs {
      volume_size = 600
      volume_type = "gp3"
    }
  }

  block_device_mappings {
    device_name = "/dev/sdg"
    ebs {
      volume_type = "gp3"
    }
  }

  block_device_mappings {
    device_name = "/dev/sdh"
    ebs {
      volume_size = 10
    }
  }
}

resource "aws_instance" "typed" {
  launch_template {
    id = aws_launch_template.typed.id
  }
}

# The plan did not read this image, so the usage file is asked for the type.
resource "aws_launch_template" "not_read" {
  name          = "not_read"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 40
    }
  }
}

resource "aws_instance" "not_read" {
  launch_template {
    id = aws_launch_template.not_read.id
  }
}

resource "aws_autoscaling_group" "not_read" {
  max_size           = 1
  min_size           = 1
  availability_zones = ["eu-central-1a"]

  launch_template {
    id      = aws_launch_template.not_read.id
    version = aws_launch_template.not_read.latest_version
  }
}

# An ebs_block_device that states no type is a gp2, as /dev/sdh is. The image
# holds /dev/sdf too, and no page says whose type that one gets.
resource "aws_instance" "own" {
  ami           = data.aws_ami.app.id
  instance_type = "m7i.large"

  ebs_block_device {
    device_name = "/dev/sdf"
    volume_size = 600
  }

  ebs_block_device {
    device_name = "/dev/sdh"
    volume_size = 10
  }
}

resource "aws_spot_instance_request" "own" {
  ami           = data.aws_ami.app.id
  instance_type = "m7i.large"

  ebs_block_device {
    device_name = "/dev/sdf"
    volume_size = 600
  }

  ebs_block_device {
    device_name = "/dev/sdh"
    volume_size = 10
  }
}

resource "aws_spot_fleet_request" "own" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 2

  launch_specification {
    ami           = data.aws_ami.app.id
    instance_type = "m7i.large"

    ebs_block_device {
      device_name = "/dev/sdf"
      volume_size = 600
    }

    ebs_block_device {
      device_name = "/dev/sdh"
      volume_size = 10
    }
  }
}
