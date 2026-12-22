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

# Twelve nodes of four kinds. A volume of 200 GiB includes 3,000 IOPS and 250
# MiB/s, so it pays for 1,000 IOPS and 50 MiB/s.
resource "aws_opensearch_domain" "logs" {
  domain_name    = "logs"
  engine_version = "OpenSearch_2.11"

  cluster_config {
    instance_type            = "r6g.large.search"
    instance_count           = 3
    zone_awareness_enabled   = true
    dedicated_master_enabled = true
    dedicated_master_type    = "m6g.large.search"
    dedicated_master_count   = 3
    warm_enabled             = true
    warm_type                = "ultrawarm1.medium.search"
    warm_count               = 4

    zone_awareness_config {
      availability_zone_count = 3
    }

    node_options {
      node_type = "coordinator"

      node_config {
        enabled = true
        type    = "m5.xlarge.search"
        count   = 2
      }
    }
  }

  ebs_options {
    ebs_enabled = true
    volume_type = "gp3"
    volume_size = 200
    iops        = 4000
    throughput  = 300
  }
}

# Among the oldest versions, which pay the price of their nodes twice since
# November 2026.
resource "aws_opensearch_domain" "old" {
  domain_name    = "old"
  engine_version = "Elasticsearch_7.4"

  cluster_config {
    instance_type            = "r6g.large.search"
    instance_count           = 2
    dedicated_master_enabled = true
    dedicated_master_type    = "t3.small.search"
    dedicated_master_count   = 3
    warm_enabled             = true
    warm_type                = "ultrawarm1.medium.search"
    warm_count               = 2

    node_options {
      node_type = "coordinator"

      node_config {
        enabled = true
        type    = "m5.large.search"
        count   = 2
      }
    }
  }

  ebs_options {
    ebs_enabled = true
    volume_type = "gp2"
    volume_size = 100
  }
}

# Extended Support by the normalized hour, 8 for an xlarge and 1 for a small.
resource "aws_opensearch_domain" "older" {
  domain_name    = "older"
  engine_version = "Elasticsearch_5.6"

  cluster_config {
    instance_type            = "m5.xlarge.search"
    instance_count           = 2
    dedicated_master_enabled = true
    dedicated_master_type    = "t3.small.search"
    dedicated_master_count   = 3
  }

  ebs_options {
    ebs_enabled = true
    volume_type = "standard"
    volume_size = 100
  }
}

# A volume of 4,000 GiB includes 12,000 IOPS and 500 MiB/s.
resource "aws_opensearch_domain" "vectors" {
  domain_name    = "vectors"
  engine_version = "OpenSearch_2.19"

  cluster_config {
    instance_type  = "or1.large.search"
    instance_count = 2
  }

  ebs_options {
    ebs_enabled = true
    volume_type = "gp3"
    volume_size = 4000
    iops        = 13000
    throughput  = 593
  }
}

resource "aws_opensearch_domain" "orders" {
  domain_name    = "orders"
  engine_version = "OpenSearch_3.1"

  cluster_config {
    instance_type  = "m6g.large.search"
    instance_count = 2
  }

  ebs_options {
    ebs_enabled = true
    volume_type = "io1"
    volume_size = 100
    iops        = 2000
  }
}

# Its disks are the instance's own.
resource "aws_opensearch_domain" "local" {
  domain_name    = "local"
  engine_version = "OpenSearch_3.1"

  cluster_config {
    instance_type  = "i3.large.search"
    instance_count = 2
  }

  ebs_options {
    ebs_enabled = false
  }
}

resource "aws_elasticsearch_domain" "archive" {
  domain_name           = "archive"
  elasticsearch_version = "6.3"

  cluster_config {
    instance_type            = "m5.large.elasticsearch"
    instance_count           = 2
    dedicated_master_enabled = true
    dedicated_master_type    = "t3.small.elasticsearch"
    dedicated_master_count   = 3
    warm_enabled             = true
    warm_type                = "ultrawarm1.medium.elasticsearch"
    warm_count               = 2
  }

  ebs_options {
    ebs_enabled = true
    volume_type = "io1"
    volume_size = 100
    iops        = 1000
  }
}

# One in a group, whose capacity the group sets.
resource "aws_opensearchserverless_collection" "agents" {
  name                  = "agents"
  type                  = "SEARCH"
  collection_group_name = "agents"
}

resource "aws_elasticsearch_domain" "metrics" {
  domain_name           = "metrics"
  elasticsearch_version = "5.6"

  cluster_config {
    instance_type  = "m5.large.elasticsearch"
    instance_count = 3
  }

  ebs_options {
    ebs_enabled = true
    volume_type = "gp3"
    volume_size = 171
    iops        = 3500
    throughput  = 260
  }
}

resource "aws_opensearchserverless_collection" "docs" {
  name             = "docs"
  type             = "SEARCH"
  standby_replicas = "DISABLED"
}

# A second collection shares the compute of the first.
resource "aws_opensearchserverless_collection" "guides" {
  name = "guides"
  type = "SEARCH"
}

resource "aws_osis_pipeline" "logs" {
  pipeline_name               = "logs"
  min_units                   = 2
  max_units                   = 8
  pipeline_configuration_body = "version: \"2\""
}
