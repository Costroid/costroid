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

resource "terraform_data" "choices" {
  input = {
    version = "OpenSearch_2.11"
    type    = "m6g.large.search"
    units   = 2
  }
}

resource "aws_opensearch_domain" "version" {
  domain_name    = "version"
  engine_version = terraform_data.choices.output.version

  cluster_config {
    instance_type = "m6g.large.search"
  }

  ebs_options {
    ebs_enabled = true
    volume_type = "gp3"
    volume_size = 170
    throughput  = 125
  }
}

resource "aws_opensearch_domain" "type" {
  domain_name    = "type"
  engine_version = "OpenSearch_3.1"

  cluster_config {
    instance_type = terraform_data.choices.output.type
  }

  # Its type is left to AWS.
  ebs_options {
    ebs_enabled = true
    volume_size = 20
  }
}

# The plan states no node and no version.
resource "aws_opensearch_domain" "bare" {
  domain_name = "bare"
}

# A version the table of dates does not hold.
resource "aws_opensearch_domain" "untold" {
  domain_name    = "untold"
  engine_version = "OpenSearch_2.10"

  cluster_config {
    instance_type  = "or1.large.search"
    instance_count = 2
  }
}

resource "aws_elasticsearch_domain" "untold" {
  domain_name           = "untold"
  elasticsearch_version = "7.5"

  cluster_config {
    instance_type            = "m5.large.elasticsearch"
    dedicated_master_enabled = true
    dedicated_master_type    = "m5.large.elasticsearch"
  }
}

# The first collection of the plan, with no standby replicas.
resource "aws_opensearchserverless_collection" "one" {
  name             = "one"
  type             = "SEARCH"
  standby_replicas = "DISABLED"
}

resource "aws_osis_pipeline" "logs" {
  pipeline_name               = "logs"
  min_units                   = terraform_data.choices.output.units
  max_units                   = 8
  pipeline_configuration_body = "version: \"2\""
}
