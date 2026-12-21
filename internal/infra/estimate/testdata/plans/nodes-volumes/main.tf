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

# Provisioned IOPS on io1, which has one price for them.
resource "aws_launch_template" "io1" {
  name = "io1"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 100
      volume_type = "io1"
      iops        = 3000
    }
  }
}

resource "aws_eks_node_group" "io1" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = [aws_subnet.app.id]
  instance_types = ["c7i.large"]

  launch_template {
    id      = aws_launch_template.io1.id
    version = "1"
  }

  scaling_config {
    desired_size = 2
    min_size     = 2
    max_size     = 2
  }
}

# Past the last bound of io2's tiers.
resource "aws_launch_template" "tiers" {
  name = "tiers"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 500
      volume_type = "io2"
      iops        = 100000
    }
  }
}

resource "aws_eks_node_group" "tiers" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = [aws_subnet.app.id]
  instance_types = ["c7i.large"]

  launch_template {
    id      = aws_launch_template.tiers.id
    version = "1"
  }

  scaling_config {
    desired_size = 2
    min_size     = 2
    max_size     = 2
  }
}

# Exactly what gp3 includes, so nothing past the storage is billed.
resource "aws_launch_template" "baseline" {
  name = "baseline"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 40
      volume_type = "gp3"
      iops        = 3000
      throughput  = 125
    }
  }
}

resource "aws_eks_node_group" "baseline" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = [aws_subnet.app.id]
  instance_types = ["c7i.large"]

  launch_template {
    id      = aws_launch_template.baseline.id
    version = "1"
  }

  scaling_config {
    desired_size = 2
    min_size     = 2
    max_size     = 2
  }
}

# The magnetic type, whose usage type names no kind.
resource "aws_launch_template" "magnetic" {
  name = "magnetic"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 30
      volume_type = "standard"
    }
  }
}

resource "aws_eks_node_group" "magnetic" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = [aws_subnet.app.id]
  instance_types = ["c7i.large"]

  launch_template {
    id      = aws_launch_template.magnetic.id
    version = "1"
  }

  scaling_config {
    desired_size = 2
    min_size     = 2
    max_size     = 2
  }
}

# The second volume and the monitoring are named and not priced.
resource "aws_launch_template" "watched" {
  name = "watched"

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
      volume_size = 200
      volume_type = "st1"
    }
  }

  monitoring {
    enabled = true
  }
}

resource "aws_eks_node_group" "watched" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = [aws_subnet.app.id]
  instance_types = ["c7i.large"]

  launch_template {
    id      = aws_launch_template.watched.id
    version = "1"
  }

  scaling_config {
    desired_size = 1
    min_size     = 1
    max_size     = 1
  }
}

# Paid for with its block, so its hours are not priced.
resource "aws_launch_template" "block" {
  name = "block"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
      volume_type = "gp3"
    }
  }

  instance_market_options {
    market_type = "capacity-block"
  }
}

resource "aws_eks_node_group" "block" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = [aws_subnet.app.id]
  instance_types = ["c7i.large"]
  capacity_type  = "CAPACITY_BLOCK"

  launch_template {
    id      = aws_launch_template.block.id
    version = "1"
  }

  scaling_config {
    desired_size = 1
    min_size     = 1
    max_size     = 1
  }
}
