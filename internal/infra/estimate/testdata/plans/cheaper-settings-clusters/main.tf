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

# A document database and a graph database on classes that have the same size on
# Graviton.
resource "aws_docdb_cluster" "orders" {
  cluster_identifier  = "orders"
  engine_version      = "5.0.0"
  skip_final_snapshot = true
}

resource "aws_docdb_cluster_instance" "orders" {
  cluster_identifier = aws_docdb_cluster.orders.id
  instance_class     = "db.t3.medium"
}

resource "aws_neptune_cluster" "links" {
  cluster_identifier  = "links"
  skip_final_snapshot = true
}

resource "aws_neptune_cluster_instance" "links" {
  cluster_identifier = aws_neptune_cluster.links.id
  instance_class     = "db.t3.medium"
}
