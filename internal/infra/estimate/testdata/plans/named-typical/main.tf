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

# Groups that name their templates by name. This one is a T2 told to run in
# unlimited mode, with detailed monitoring, public addresses, and a second
# volume that has more than the storage includes.
resource "aws_launch_template" "busy" {
  name          = "busy"
  image_id      = "ami-00000000000000000"
  instance_type = "t2.medium"

  credit_specification {
    cpu_credits = "unlimited"
  }

  monitoring {
    enabled = true
  }

  network_interfaces {
    associate_public_ip_address = true
  }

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
      volume_size = 30
      volume_type = "gp3"
      iops        = 3500
      throughput  = 200
    }
  }
}

resource "aws_autoscaling_group" "busy" {
  name                = "busy"
  min_size            = 2
  max_size            = 2
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    name = aws_launch_template.busy.name
  }
}

resource "aws_eks_node_group" "busy" {
  cluster_name    = "main"
  node_group_name = "busy"
  node_role_arn   = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids      = [aws_subnet.app.id]

  scaling_config {
    desired_size = 2
    max_size     = 2
    min_size     = 2
  }

  launch_template {
    name    = aws_launch_template.busy.name
    version = "1"
  }
}

# Standard mode, which bills no credits: stated for the first, and what a T2
# starts in for the second.
resource "aws_launch_template" "calm" {
  name          = "calm"
  image_id      = "ami-00000000000000000"
  instance_type = "t3.medium"

  credit_specification {
    cpu_credits = "standard"
  }
}

resource "aws_autoscaling_group" "calm" {
  name                = "calm"
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.calm.id
  }
}

resource "aws_eks_node_group" "calm" {
  cluster_name    = "main"
  node_group_name = "calm"
  node_role_arn   = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids      = [aws_subnet.app.id]

  scaling_config {
    desired_size = 1
    max_size     = 1
    min_size     = 1
  }

  launch_template {
    id      = aws_launch_template.calm.id
    version = "1"
  }
}

resource "aws_launch_template" "small" {
  name          = "small"
  image_id      = "ami-00000000000000000"
  instance_type = "t2.medium"
}

resource "aws_autoscaling_group" "small" {
  name                = "small"
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.small.id
  }
}

resource "aws_eks_node_group" "small" {
  cluster_name    = "main"
  node_group_name = "small"
  node_role_arn   = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids      = [aws_subnet.app.id]

  scaling_config {
    desired_size = 1
    max_size     = 1
    min_size     = 1
  }

  launch_template {
    id      = aws_launch_template.small.id
    version = "1"
  }
}

resource "aws_launch_template" "named_calm" {
  name          = "named_calm"
  image_id      = "ami-00000000000000000"
  instance_type = "t3.medium"

  credit_specification {
    cpu_credits = "standard"
  }
}

resource "aws_autoscaling_group" "named_calm" {
  name                = "named_calm"
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    name = aws_launch_template.named_calm.name
  }
}

# Dedicated and Spot, both by name.
resource "aws_launch_template" "held" {
  name          = "held"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  placement {
    tenancy = "dedicated"
  }
}

resource "aws_autoscaling_group" "held" {
  name                = "held"
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    name = aws_launch_template.held.name
  }
}

resource "aws_launch_template" "spot" {
  name          = "spot"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  instance_market_options {
    market_type = "spot"
    spot_options {
      max_price = "0.05"
    }
  }
}

resource "aws_autoscaling_group" "spot" {
  name                = "spot"
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    name = aws_launch_template.spot.name
  }
}

# A launch configuration whose gp3 volumes state neither IOPS nor throughput.
resource "aws_launch_configuration" "plain" {
  name              = "plain"
  image_id          = "ami-00000000000000000"
  instance_type     = "m7i.large"
  enable_monitoring = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  ebs_block_device {
    device_name = "/dev/xvdb"
    volume_type = "gp3"
    volume_size = 40
  }
}

resource "aws_autoscaling_group" "plain" {
  name                 = "plain"
  min_size             = 1
  max_size             = 1
  desired_capacity     = 1
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = aws_launch_configuration.plain.name
}

# An io2 root volume in the second tier of IOPS, and a magnetic volume.
resource "aws_launch_configuration" "mixed" {
  name              = "mixed"
  image_id          = "ami-00000000000000000"
  instance_type     = "m7i.large"
  enable_monitoring = false

  root_block_device {
    volume_type = "io2"
    volume_size = 100
    iops        = 40000
  }

  ebs_block_device {
    device_name = "/dev/xvdb"
    volume_type = "standard"
    volume_size = 10
  }
}

resource "aws_autoscaling_group" "mixed" {
  name                 = "mixed"
  min_size             = 1
  max_size             = 1
  desired_capacity     = 1
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = aws_launch_configuration.mixed.name
}
