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


resource "aws_eks_cluster" "legacy" {
  name     = "legacy"
  role_arn = "arn:aws:iam::000000000000:role/eks"
  version  = "1.34"
  vpc_config {
    subnet_ids = ["subnet-00000000000000001", "subnet-00000000000000002"]
  }
}

resource "aws_eks_cluster" "pinned" {
  name     = "pinned"
  role_arn = "arn:aws:iam::000000000000:role/eks"
  version  = "1.34"
  upgrade_policy {
    support_type = "STANDARD"
  }
  vpc_config {
    subnet_ids = ["subnet-00000000000000001", "subnet-00000000000000002"]
  }
}

resource "aws_eks_cluster" "busy" {
  name     = "busy"
  role_arn = "arn:aws:iam::000000000000:role/eks"
  version  = "1.36"
  control_plane_scaling_config {
    tier = "tier-xl"
  }
  vpc_config {
    subnet_ids = ["subnet-00000000000000001", "subnet-00000000000000002"]
  }
}
