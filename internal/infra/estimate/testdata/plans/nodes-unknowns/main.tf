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

# Spot nodes' hours are not priced.
resource "aws_eks_node_group" "spot" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = aws_subnet.app[*].id
  instance_types = ["m7i.large", "c7i.large"]
  capacity_type  = "SPOT"

  scaling_config {
    desired_size = 3
    min_size     = 0
    max_size     = 9
  }
}

# A template the plan does not hold: its instance type is not known, and the
# type EKS falls back to is not assumed.
resource "aws_eks_node_group" "elsewhere" {
  cluster_name  = "main"
  node_role_arn = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids    = aws_subnet.app[*].id

  launch_template {
    id      = "lt-00000000000000000"
    version = "1"
  }

  scaling_config {
    desired_size = 2
    min_size     = 2
    max_size     = 2
  }
}

# The template states neither a type nor a volume, and the image is its own,
# so the usage file states the operating system.
resource "aws_launch_template" "custom" {
  name     = "custom"
  image_id = "ami-00000000000000000"
}

resource "aws_eks_node_group" "custom" {
  cluster_name  = "main"
  node_role_arn = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids    = ["subnet-00000000000000000"]
  ami_type      = "CUSTOM"

  launch_template {
    id      = aws_launch_template.custom.id
    version = "1"
  }

  scaling_config {
    desired_size = 1
    min_size     = 1
    max_size     = 1
  }

  warm_pool_config {
    min_size = 1
  }
}

# The size is not known until apply.
resource "terraform_data" "size" {
  input = 3
}

resource "aws_eks_node_group" "later" {
  cluster_name   = "main"
  node_role_arn  = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids     = aws_subnet.app[*].id
  instance_types = ["m7i.large"]

  scaling_config {
    desired_size = terraform_data.size.output
    min_size     = 1
    max_size     = 5
  }
}
