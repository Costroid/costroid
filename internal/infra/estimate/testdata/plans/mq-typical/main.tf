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

# One ActiveMQ broker, whose storage is EFS.
resource "aws_mq_broker" "single" {
  broker_name        = "single"
  engine_type        = "ActiveMQ"
  engine_version     = "5.19"
  host_instance_type = "mq.t3.micro"

  user {
    username = "invented"
    password = "invented-pass"
  }
}

# A pair of ActiveMQ brokers in two zones.
resource "aws_mq_broker" "standby" {
  broker_name        = "standby"
  engine_type        = "ActiveMQ"
  engine_version     = "5.19"
  host_instance_type = "mq.m5.large"
  deployment_mode    = "ACTIVE_STANDBY_MULTI_AZ"

  user {
    username = "invented"
    password = "invented-pass"
  }
}

# ActiveMQ with its messages in EBS.
resource "aws_mq_broker" "fast" {
  broker_name        = "fast"
  engine_type        = "ActiveMQ"
  engine_version     = "5.19"
  host_instance_type = "mq.m5.large"
  storage_type       = "ebs"

  user {
    username = "invented"
    password = "invented-pass"
  }
}

# One RabbitMQ broker.
resource "aws_mq_broker" "rabbit" {
  broker_name        = "rabbit"
  engine_type        = "RabbitMQ"
  engine_version     = "4.2"
  host_instance_type = "mq.m7g.large"

  user {
    username = "invented"
    password = "invented-pass"
  }
}

# A RabbitMQ cluster of three, whose price is that of the whole cluster.
resource "aws_mq_broker" "cluster" {
  broker_name        = "cluster"
  engine_type        = "RabbitMQ"
  engine_version     = "4.2"
  host_instance_type = "mq.m7g.large"
  deployment_mode    = "CLUSTER_MULTI_AZ"

  user {
    username = "invented"
    password = "invented-pass"
  }
}
