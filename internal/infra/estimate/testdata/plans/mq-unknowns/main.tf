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

# The usage file states no storage.
resource "aws_mq_broker" "unstated" {
  broker_name        = "unstated"
  engine_type        = "RabbitMQ"
  engine_version     = "4.2"
  host_instance_type = "mq.m5.large"

  user {
    username = "invented"
    password = "invented-pass"
  }
}

# AWS sells no RabbitMQ cluster of this type.
resource "aws_mq_broker" "unsold" {
  broker_name        = "unsold"
  engine_type        = "RabbitMQ"
  engine_version     = "4.2"
  host_instance_type = "mq.t3.micro"
  deployment_mode    = "CLUSTER_MULTI_AZ"

  user {
    username = "invented"
    password = "invented-pass"
  }
}

# A replica of a broker in another Region.
resource "aws_mq_broker" "copy" {
  broker_name                         = "copy"
  engine_type                         = "ActiveMQ"
  engine_version                      = "5.19"
  host_instance_type                  = "mq.m5.large"
  deployment_mode                     = "ACTIVE_STANDBY_MULTI_AZ"
  data_replication_mode               = "CRDR"
  data_replication_primary_broker_arn = "arn:aws:mq:us-east-1:111122223333:broker:first:b-0a1b2c3d-4e5f-6071-8293-a4b5c6d7e8f9"

  user {
    username = "invented"
    password = "invented-pass"
  }

  user {
    username         = "copier"
    password         = "invented-pass"
    replication_user = true
  }
}

resource "terraform_data" "mode" {
  input = "SINGLE_INSTANCE"
}

# The deployment is not known until apply.
resource "aws_mq_broker" "later" {
  broker_name        = "later"
  engine_type        = "ActiveMQ"
  engine_version     = "5.19"
  host_instance_type = "mq.m5.large"
  deployment_mode    = terraform_data.mode.output

  user {
    username = "invented"
    password = "invented-pass"
  }
}
