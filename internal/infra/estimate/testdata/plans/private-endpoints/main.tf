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

# Two subnets, so two zones.
resource "aws_msk_vpc_connection" "orders" {
  authentication     = "SASL_IAM"
  target_cluster_arn = "arn:aws:kafka:eu-central-1:111122223333:cluster/orders/11111111-2222-3333-4444-555555555555-1"
  vpc_id             = "vpc-0a1b2c3d4e5f60718"
  client_subnets     = ["subnet-0a1b2c3d4e5f60718", "subnet-0a1b2c3d4e5f60719"]
  security_groups    = ["sg-0a1b2c3d4e5f60718"]
}

resource "aws_opensearch_vpc_endpoint" "logs" {
  domain_arn = "arn:aws:es:eu-central-1:111122223333:domain/logs"

  vpc_options {
    subnet_ids = ["subnet-0a1b2c3d4e5f60718", "subnet-0a1b2c3d4e5f60719", "subnet-0a1b2c3d4e5f60720"]
  }
}

resource "aws_opensearch_authorize_vpc_endpoint_access" "partner" {
  domain_name = "logs"
  account     = "444455556666"
}

# Its subnets are not known until apply.
resource "terraform_data" "subnets" {
  input = ["subnet-0a1b2c3d4e5f60718"]
}

resource "aws_opensearchserverless_vpc_endpoint" "docs" {
  name       = "docs"
  vpc_id     = "vpc-0a1b2c3d4e5f60718"
  subnet_ids = terraform_data.subnets.output
}

# It holds 2 OCUs of each kind at every hour, and its collection's compute is
# billed to it.
resource "aws_opensearchserverless_collection_group" "busy" {
  name             = "busy"
  standby_replicas = "ENABLED"

  capacity_limits = [{
    min_indexing_capacity_in_ocu = 2
    max_indexing_capacity_in_ocu = 16
    min_search_capacity_in_ocu   = 2
    max_search_capacity_in_ocu   = 16
  }]
}

resource "aws_opensearchserverless_collection" "docs" {
  name                  = "docs"
  type                  = "SEARCH"
  collection_group_name = aws_opensearchserverless_collection_group.busy.name
}

# Its indexing is in the usage file, over its least compute.
resource "aws_opensearchserverless_collection_group" "stated" {
  name             = "stated"
  standby_replicas = "ENABLED"

  capacity_limits = [{
    min_indexing_capacity_in_ocu = 1
    max_indexing_capacity_in_ocu = 8
    min_search_capacity_in_ocu   = 0
    max_search_capacity_in_ocu   = 8
  }]
}

# No least compute, so only its use is billed.
resource "aws_opensearchserverless_collection_group" "asleep" {
  name             = "asleep"
  standby_replicas = "ENABLED"
}
