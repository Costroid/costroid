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

# The cluster and its writer run and stay. The change adds a reader, which pays
# for the cluster's version as the writer does.
resource "aws_rds_cluster" "ledger" {
  cluster_identifier  = "ledger"
  engine              = "aurora-postgresql"
  engine_version      = "13.18"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true

  lifecycle { ignore_changes = [availability_zones] }
}

resource "aws_rds_cluster_instance" "writer" {
  identifier         = "writer"
  cluster_identifier = aws_rds_cluster.ledger.id
  engine             = aws_rds_cluster.ledger.engine
  instance_class     = "db.r7g.large"
}

resource "aws_rds_cluster_instance" "reader" {
  identifier         = "reader"
  cluster_identifier = aws_rds_cluster.ledger.id
  engine             = aws_rds_cluster.ledger.engine
  instance_class     = "db.r7g.large"
}

# The template of a running instance changes. The instance keeps what it has
# until it is replaced, so there is no offer.
resource "aws_launch_template" "web" {
  name          = "web"
  image_id      = "ami-00000000000000001"
  instance_type = "m4.large"
}

resource "aws_instance" "web" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = aws_launch_template.web.id
  }

  lifecycle { ignore_changes = [security_groups] }
}
