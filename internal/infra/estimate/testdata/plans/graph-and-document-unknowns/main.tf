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

# A cluster of a global one, whose I/O to its other Regions is not priced.
resource "aws_docdb_global_cluster" "world" {
  global_cluster_identifier = "world"
  engine                    = "docdb"
}

resource "aws_docdb_cluster" "world" {
  cluster_identifier        = "world"
  global_cluster_identifier = aws_docdb_global_cluster.world.id
  skip_final_snapshot       = true
}

# Storage and a version that the plan does not know.
resource "terraform_data" "docdb" {
  input = "3.6.0"
}

resource "aws_docdb_cluster" "later" {
  cluster_identifier  = "later"
  engine_version      = terraform_data.docdb.output
  skip_final_snapshot = true
}

resource "aws_docdb_cluster_instance" "later" {
  cluster_identifier = aws_docdb_cluster.later.id
  instance_class     = "db.t3.medium"
}

# An instance of a cluster outside the plan.
resource "aws_docdb_cluster_instance" "elsewhere" {
  cluster_identifier = "elsewhere"
  instance_class     = "db.r6g.large"
}

# A class AWS does not sell.
resource "aws_docdb_cluster_instance" "unsold" {
  cluster_identifier = aws_docdb_cluster.world.id
  instance_class     = "db.r6g.96xlarge"
}

# A cluster of a global one, whose I/O to its other Regions is not priced.
resource "aws_neptune_global_cluster" "world" {
  global_cluster_identifier = "world"
  engine                    = "neptune"
}

resource "aws_neptune_cluster" "world" {
  cluster_identifier        = "world"
  global_cluster_identifier = aws_neptune_global_cluster.world.id
  skip_final_snapshot       = true
}

# Storage and a version that the plan does not know.
resource "terraform_data" "neptune" {
  input = "1.4.1.0"
}

resource "aws_neptune_cluster" "later" {
  cluster_identifier  = "later"
  engine_version      = terraform_data.neptune.output
  skip_final_snapshot = true
}

resource "aws_neptune_cluster_instance" "later" {
  cluster_identifier = aws_neptune_cluster.later.id
  instance_class     = "db.t3.medium"
}

# An instance of a cluster outside the plan.
resource "aws_neptune_cluster_instance" "elsewhere" {
  cluster_identifier = "elsewhere"
  instance_class     = "db.r6g.large"
}

# A class AWS does not sell.
resource "aws_neptune_cluster_instance" "unsold" {
  cluster_identifier = aws_neptune_cluster.world.id
  instance_class     = "db.r6g.96xlarge"
}
