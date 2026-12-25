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

# An invented image with five volumes beside its root volume, which has 4,000
# IOPS and 250 MiB/s:
#   /dev/sdb  100 GB of gp3, 5,000 IOPS and 500 MiB/s
#   /dev/sdc  200 GB of io2, 70,000 IOPS
#   /dev/sdd  500 GB of st1
#   /dev/sde  50 GB of the magnetic type
#   /dev/sdf  10 GB of io1, 500 IOPS
data "aws_ami" "layers" {
  most_recent = true
  owners      = ["self"]

  filter {
    name   = "name"
    values = ["layers"]
  }
}

# It gets one of each.
resource "aws_instance" "all" {
  ami               = data.aws_ami.layers.id
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"
}

# /dev/sdb is a volume of its own, and /dev/sdc is left out.
resource "aws_instance" "mapped" {
  ami               = data.aws_ami.layers.id
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"

  ebs_block_device {
    device_name = "/dev/sdb"
    volume_size = 20
    volume_type = "gp3"
  }

  ephemeral_block_device {
    device_name = "/dev/sdc"
    no_device   = true
  }
}

# Replaced for the newer image. It ran without three of the volumes, and with
# one that somebody attached.
resource "aws_instance" "runs" {
  ami               = data.aws_ami.layers.id
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"
}

# The plan does not tell the name of its own volume's device.
resource "aws_instance" "untold" {
  ami               = data.aws_ami.layers.id
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"

  ebs_block_device {
    device_name = aws_launch_template.less.id
    volume_size = 20
    volume_type = "gp3"
  }
}

# It runs from this image, and gets a larger type in place. It keeps the volumes
# it runs with.
resource "aws_instance" "grows" {
  ami               = data.aws_ami.layers.id
  instance_type     = "m7i.xlarge"
  availability_zone = "eu-central-1a"
}

resource "aws_spot_instance_request" "all" {
  ami               = data.aws_ami.layers.id
  instance_type     = "m7i.large"
  availability_zone = "eu-central-1a"
}

# The template takes away /dev/sdc and has 30 GB for /dev/sdd.
resource "aws_launch_template" "less" {
  name          = "less"
  image_id      = data.aws_ami.layers.id
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/sdc"
    no_device   = true
  }

  block_device_mappings {
    device_name = "/dev/sdd"
    ebs {
      volume_size = 30
      volume_type = "gp3"
    }
  }
}

resource "aws_autoscaling_group" "less" {
  availability_zones = ["eu-central-1a"]
  min_size           = 2
  max_size           = 2
  desired_capacity   = 2

  launch_template {
    id      = aws_launch_template.less.id
    version = aws_launch_template.less.latest_version
  }
}

resource "aws_eks_node_group" "less" {
  cluster_name    = "invented"
  node_group_name = "less"
  node_role_arn   = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids      = ["subnet-00000000000000000"]
  capacity_type   = "ON_DEMAND"

  launch_template {
    id      = aws_launch_template.less.id
    version = aws_launch_template.less.latest_version
  }

  scaling_config {
    min_size     = 3
    max_size     = 3
    desired_size = 3
  }
}

# The configuration takes away /dev/sdb and /dev/sdc.
resource "aws_launch_configuration" "less" {
  name          = "less"
  image_id      = data.aws_ami.layers.id
  instance_type = "m7i.large"

  ebs_block_device {
    device_name = "/dev/sdb"
    no_device   = true
  }

  ephemeral_block_device {
    device_name = "/dev/sdc"
    no_device   = true
  }
}

resource "aws_autoscaling_group" "configured" {
  availability_zones   = ["eu-central-1a"]
  min_size             = 1
  max_size             = 1
  desired_capacity     = 1
  launch_configuration = aws_launch_configuration.less.name
}

resource "aws_spot_fleet_request" "less" {
  iam_fleet_role  = "arn:aws:iam::000000000000:role/fleet"
  target_capacity = 1

  launch_specification {
    ami           = data.aws_ami.layers.id
    instance_type = "m7i.large"

    ephemeral_block_device {
      device_name  = "/dev/sdc"
      virtual_name = "ephemeral0"
    }
  }
}

# The plan does not tell which device the template maps.
resource "aws_launch_template" "untold" {
  name          = "untold"
  image_id      = data.aws_ami.layers.id
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = aws_launch_template.less.id
    ebs {
      volume_size = 30
      volume_type = "gp3"
    }
  }
}

resource "aws_ec2_fleet" "untold" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.untold.id
      version            = aws_launch_template.untold.latest_version
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 1
  }
}
