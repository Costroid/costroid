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

# Hybrid nodes of 96 vCPUs in the first tier.
resource "aws_eks_cluster" "edge" {
  name     = "edge"
  role_arn = "arn:aws:iam::123456789012:role/eks"
  version  = "1.36"

  vpc_config {
    subnet_ids = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }

  access_config {
    authentication_mode = "API"
  }

  remote_network_config {
    remote_node_networks {
      cidrs = ["10.80.0.0/16"]
    }
  }
}

# Hybrid nodes past the last tier.
resource "aws_eks_cluster" "fleet" {
  name     = "fleet"
  role_arn = "arn:aws:iam::123456789012:role/eks"
  version  = "1.36"

  vpc_config {
    subnet_ids = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }

  access_config {
    authentication_mode = "API"
  }

  remote_network_config {
    remote_node_networks {
      cidrs = ["10.80.0.0/16"]
    }
  }
}

# Hybrid nodes the usage file does not count.
resource "aws_eks_cluster" "unstated" {
  name     = "unstated"
  role_arn = "arn:aws:iam::123456789012:role/eks"
  version  = "1.36"

  vpc_config {
    subnet_ids = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }

  access_config {
    authentication_mode = "API"
  }

  remote_network_config {
    remote_node_networks {
      cidrs = ["10.80.0.0/16"]
    }
  }
}
