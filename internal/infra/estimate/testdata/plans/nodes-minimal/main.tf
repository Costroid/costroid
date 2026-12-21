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

# With no instance type, EKS runs t3.medium. No page of AWS states the type of
# the volume it gives each node, so the volume is named and not priced.
resource "aws_eks_node_group" "default" {
  cluster_name  = "main"
  node_role_arn = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids    = aws_subnet.app[*].id

  scaling_config {
    desired_size = 2
    min_size     = 1
    max_size     = 4
  }
}
