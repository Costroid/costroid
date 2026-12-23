terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "6.75.0" }
  }
}

# No AWS account: invented keys, which a plan with -refresh=false never sends.
provider "aws" {
  region                      = "eu-central-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

# terraform.tfstate has a value for each setting that this configuration no
# longer states: a volume's size, type and speed, a service's processor and
# scaling, a file system's zone, and a node group's instances.
resource "aws_ebs_volume_copy" "fast" {
  source_volume_id = "vol-0123456789abcdef0"
}

resource "aws_ecs_express_gateway_service" "web" {
  execution_role_arn      = "arn:aws:iam::123456789012:role/run"
  infrastructure_role_arn = "arn:aws:iam::123456789012:role/infra"

  primary_container {
    image = "example"
  }
}

resource "aws_efs_file_system" "shared" {
  creation_token = "shared"
}

resource "aws_eks_node_group" "arm" {
  cluster_name    = "shop"
  node_group_name = "arm"
  node_role_arn   = "arn:aws:iam::123456789012:role/node"
  subnet_ids      = ["subnet-0123456789abcdef0"]

  scaling_config {
    desired_size = 2
    min_size     = 2
    max_size     = 4
  }
}

resource "aws_rds_cluster_instance" "reports" {
  cluster_identifier = "reports"
  identifier         = "reports-1"
  engine             = "aurora-postgresql"
  instance_class     = "db.r7g.large"
}
