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


resource "aws_eks_cluster" "fresh" {
  name     = "fresh"
  role_arn = "arn:aws:iam::000000000000:role/eks"
  vpc_config {
    subnet_ids = ["subnet-00000000000000001", "subnet-00000000000000002"]
  }
}

resource "aws_eks_cluster" "ancient" {
  name     = "ancient"
  role_arn = "arn:aws:iam::000000000000:role/eks"
  version  = "1.29"
  vpc_config {
    subnet_ids = ["subnet-00000000000000001", "subnet-00000000000000002"]
  }
}

resource "aws_eks_cluster" "auto" {
  name                          = "auto"
  role_arn                      = "arn:aws:iam::000000000000:role/eks"
  version                       = "1.37"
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
    subnet_ids = ["subnet-00000000000000001", "subnet-00000000000000002"]
  }
}

resource "aws_eks_cluster" "hybrid" {
  name     = "hybrid"
  role_arn = "arn:aws:iam::000000000000:role/eks"
  version  = "1.37"
  access_config {
    authentication_mode = "API"
  }
  remote_network_config {
    remote_node_networks {
      cidrs = ["172.16.0.0/18"]
    }
  }
  vpc_config {
    subnet_ids = ["subnet-00000000000000001", "subnet-00000000000000002"]
  }
}

resource "aws_eks_cluster" "local" {
  name     = "local"
  role_arn = "arn:aws:iam::000000000000:role/eks"
  version  = "1.37"
  outpost_config {
    control_plane_instance_type = "m5.large"
    outpost_arns                = ["arn:aws:outposts:eu-central-1:000000000000:outpost/op-00000000000000000"]
  }
  vpc_config {
    subnet_ids = ["subnet-00000000000000001"]
  }
}

resource "aws_eks_cluster" "upgraded" {
  name     = "upgraded"
  role_arn = "arn:aws:iam::000000000000:role/eks"
  version  = "1.35"
  vpc_config {
    subnet_ids = ["subnet-00000000000000001", "subnet-00000000000000002"]
  }
}
