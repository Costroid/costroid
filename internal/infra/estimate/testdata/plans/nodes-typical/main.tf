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
  cidr_block        = "10.0.9.0/24"
  availability_zone = "eu-central-1-ist-1a"
}

# The first type of the list is the one On-Demand nodes start as.
resource "aws_eks_node_group" "general" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = aws_subnet.app[*].id
  instance_types = ["m7g.large", "m7i.large"]
  ami_type       = "AL2023_ARM_64_STANDARD"
  capacity_type  = "ON_DEMAND"
  disk_size      = 100

  scaling_config {
    desired_size = 3
    min_size     = 1
    max_size     = 6
  }
}

resource "aws_eks_node_group" "windows" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = aws_subnet.app[*].id
  instance_types = ["m7i.large"]
  ami_type       = "WINDOWS_CORE_2022_x86_64"

  scaling_config {
    desired_size = 1
    min_size     = 1
    max_size     = 1
  }
}

# The launch template states the type and the volume.
resource "aws_launch_template" "edge" {
  name          = "edge"
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 60
      volume_type = "gp2"
    }
  }

  network_interfaces {
    associate_public_ip_address = false
  }
}

resource "aws_eks_node_group" "edge" {
  cluster_name  = "main"
  node_role_arn = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids    = [aws_subnet.edge.id]

  launch_template {
    id      = aws_launch_template.edge.id
    version = aws_launch_template.edge.latest_version
  }

  scaling_config {
    desired_size = 2
    min_size     = 2
    max_size     = 2
  }
}

# The template states the volume and the group the type; the template is
# named, and gives each node a public address.
resource "aws_launch_template" "fast" {
  name = "fast"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 50
      volume_type = "gp3"
      iops        = 4000
      throughput  = 250
    }
  }

  network_interfaces {
    associate_public_ip_address = true
  }
}

resource "aws_eks_node_group" "fast" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = aws_subnet.app[*].id
  instance_types = ["m7i.large"]
  ami_type       = "BOTTLEROCKET_x86_64"

  launch_template {
    name    = aws_launch_template.fast.name
    version = "$Latest"
  }

  scaling_config {
    desired_size = 2
    min_size     = 2
    max_size     = 4
  }
}

# EKS Auto Mode: the usage file states what it runs.
resource "aws_eks_cluster" "auto" {
  name                          = "auto"
  role_arn                      = "arn:aws:iam::000000000000:role/eks"
  version                       = "1.36"
  bootstrap_self_managed_addons = false

  compute_config {
    enabled       = true
    node_pools    = ["general-purpose"]
    node_role_arn = "arn:aws:iam::000000000000:role/nodes"
  }

  kubernetes_network_config {
    elastic_load_balancing {
      enabled = true
    }
  }

  storage_config {
    block_storage {
      enabled = true
    }
  }

  vpc_config {
    subnet_ids = aws_subnet.app[*].id
  }
}
