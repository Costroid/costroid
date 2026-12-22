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

resource "aws_vpc" "main" {
  cidr_block = "10.0.0.0/16"
}

resource "aws_subnet" "a" {
  vpc_id            = aws_vpc.main.id
  cidr_block        = "10.0.1.0/24"
  availability_zone = "eu-central-1a"
}

# Spot by its own options, and by its template's.
resource "aws_instance" "own" {
  ami                         = "ami-00000000000000000"
  instance_type               = "m7i.large"
  subnet_id                   = aws_subnet.a.id
  associate_public_ip_address = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  instance_market_options {
    market_type = "spot"
    spot_options {
      max_price = "0.05"
    }
  }
}

resource "aws_launch_template" "spot" {
  name          = "spot"
  image_id      = "ami-00000000000000000"
  instance_type = "c7i.large"

  instance_market_options {
    market_type = "spot"
    spot_options {
      max_price = "0.04"
    }
  }
}

resource "aws_instance" "from_template" {
  instance_type               = "c7i.large"
  subnet_id                   = aws_subnet.a.id
  associate_public_ip_address = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  launch_template {
    name = aws_launch_template.spot.name
  }
}

resource "aws_launch_template" "plain" {
  name          = "plain"
  image_id      = "ami-00000000000000000"
  instance_type = "c7i.large"
}

# A template that asks for no market is On-Demand.
resource "aws_instance" "plain" {
  instance_type               = "c7i.large"
  subnet_id                   = aws_subnet.a.id
  associate_public_ip_address = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  launch_template {
    id = aws_launch_template.plain.id
  }
}

# A Capacity Block is paid for up front.
resource "aws_instance" "block" {
  ami                         = "ami-00000000000000000"
  instance_type               = "m7i.large"
  subnet_id                   = aws_subnet.a.id
  associate_public_ip_address = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  instance_market_options {
    market_type = "capacity-block"
  }
}

# The usage file expects 30% of the On-Demand price.
resource "aws_spot_instance_request" "worker" {
  ami                         = "ami-00000000000000000"
  instance_type               = "t3.medium"
  spot_price                  = "0.03"
  subnet_id                   = aws_subnet.a.id
  associate_public_ip_address = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 30
  }
}

resource "aws_launch_template" "web" {
  name          = "web"
  image_id      = "ami-00000000000000000"
  instance_type = "m7g.large"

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

# Two of the four instances are On-Demand, and the usage file expects 35% for the others.
resource "aws_autoscaling_group" "web" {
  name                = "web"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 4
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = "m7i.large"
      }
    }
    instances_distribution {
      on_demand_base_capacity                  = 1
      on_demand_percentage_above_base_capacity = 30
    }
  }
}

resource "aws_eks_node_group" "spot" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::123456789012:role/node"
  subnet_ids     = [aws_subnet.a.id]
  capacity_type  = "SPOT"
  instance_types = ["m7i.large", "c7i.large"]

  scaling_config {
    desired_size = 3
    min_size     = 1
    max_size     = 6
  }
}

resource "aws_eks_cluster" "both" {
  name                          = "both"
  role_arn                      = "arn:aws:iam::123456789012:role/eks"
  version                       = "1.36"
  bootstrap_self_managed_addons = false

  access_config {
    authentication_mode = "API"
  }

  compute_config {
    enabled       = true
    node_pools    = ["general-purpose"]
    node_role_arn = "arn:aws:iam::123456789012:role/node"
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
    subnet_ids = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }
}

resource "aws_eks_cluster" "spot_alone" {
  name                          = "spot_alone"
  role_arn                      = "arn:aws:iam::123456789012:role/eks"
  version                       = "1.36"
  bootstrap_self_managed_addons = false

  access_config {
    authentication_mode = "API"
  }

  compute_config {
    enabled       = true
    node_pools    = ["general-purpose"]
    node_role_arn = "arn:aws:iam::123456789012:role/node"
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
    subnet_ids = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }
}
