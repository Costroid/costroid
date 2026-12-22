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

# The usage file states nothing, so storage and snapshots are left out.
resource "aws_redshift_cluster" "bare" {
  cluster_identifier  = "bare"
  node_type           = "ra3.4xlarge"
  master_username     = "analyst"
  master_password     = "Invented-1"
  skip_final_snapshot = true
}

# The plan does not know whether the cluster runs in two zones, nor how many
# nodes it has.
resource "terraform_data" "zones" {
  input = true
}

resource "terraform_data" "nodes" {
  input = 4
}

resource "aws_redshift_cluster" "later" {
  cluster_identifier  = "later"
  node_type           = "ra3.xlplus"
  cluster_type        = "multi-node"
  number_of_nodes     = terraform_data.nodes.output
  multi_az            = terraform_data.zones.output
  master_username     = "analyst"
  master_password     = "Invented-1"
  skip_final_snapshot = true
}

resource "aws_redshift_cluster" "unsold" {
  cluster_identifier  = "unsold"
  node_type           = "ds2.xlarge"
  master_username     = "analyst"
  master_password     = "Invented-1"
  skip_final_snapshot = true
}

resource "aws_redshiftserverless_workgroup" "adhoc" {
  namespace_name = "elsewhere"
  workgroup_name = "adhoc"
}
