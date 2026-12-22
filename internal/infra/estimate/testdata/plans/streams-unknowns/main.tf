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

resource "terraform_data" "later" {
  input = "PROVISIONED"
}

# Its mode is not known before the apply.
resource "aws_kinesis_stream" "mode" {
  name        = "mode"
  shard_count = 2

  stream_mode_details {
    stream_mode = terraform_data.later.output
  }
}

resource "aws_kinesis_stream_consumer" "mode" {
  name       = "mode"
  stream_arn = aws_kinesis_stream.mode.arn
}

# Its stream is not in the plan.
resource "aws_kinesis_stream_consumer" "partner" {
  name       = "partner"
  stream_arn = "arn:aws:kinesis:eu-central-1:123456789012:stream/partner"
}

resource "aws_kinesis_stream" "burst" {
  name                = "burst"
  shard_level_metrics = ["IncomingBytes"]

  stream_mode_details {
    stream_mode = "ON_DEMAND"
  }
}

resource "aws_kinesis_stream" "kept" {
  name             = "kept"
  retention_period = 25

  stream_mode_details {
    stream_mode = "ON_DEMAND"
  }
}

resource "aws_kinesis_firehose_delivery_stream" "partitions" {
  name        = "partitions"
  destination = "extended_s3"

  extended_s3_configuration {
    role_arn   = "arn:aws:iam::123456789012:role/streams"
    bucket_arn = "arn:aws:s3:::records"

    dynamic_partitioning_configuration {
      enabled = true
    }

    processing_configuration {
      enabled = true

      processors {
        type = "MetadataExtraction"

        parameters {
          parameter_name  = "JsonParsingEngine"
          parameter_value = "JQ-1.6"
        }

        parameters {
          parameter_name  = "MetadataExtractionQuery"
          parameter_value = "{customer:.customer}"
        }
      }

      processors {
        type = "Decompression"

        parameters {
          parameter_name  = "CompressionFormat"
          parameter_value = "GZIP"
        }
      }
    }
  }
}

resource "aws_kinesis_firehose_delivery_stream" "search" {
  name        = "search"
  destination = "opensearch"

  opensearch_configuration {
    domain_arn = "arn:aws:es:eu-central-1:123456789012:domain/orders"
    role_arn   = "arn:aws:iam::123456789012:role/streams"
    index_name = "orders"

    vpc_config {
      subnet_ids         = ["subnet-0a"]
      security_group_ids = ["sg-0a"]
      role_arn           = "arn:aws:iam::123456789012:role/streams"
    }

    s3_configuration {
      role_arn   = "arn:aws:iam::123456789012:role/streams"
      bucket_arn = "arn:aws:s3:::records"
    }
  }
}

resource "aws_msk_cluster" "untold" {
  cluster_name           = "untold"
  kafka_version          = "3.8.x"
  number_of_broker_nodes = 3

  broker_node_group_info {
    instance_type   = terraform_data.later.output
    client_subnets  = ["subnet-0a", "subnet-0b", "subnet-0c"]
    security_groups = ["sg-0a"]
  }
}

resource "aws_msk_cluster" "bare" {
  cluster_name           = "bare"
  kafka_version          = "3.8.x"
  number_of_broker_nodes = 2

  broker_node_group_info {
    instance_type   = "kafka.m5.large"
    client_subnets  = ["subnet-0a", "subnet-0b", "subnet-0c"]
    security_groups = ["sg-0a"]
  }
}

resource "aws_msk_cluster" "more" {
  cluster_name           = "more"
  kafka_version          = "3.8.x"
  number_of_broker_nodes = 2
  storage_mode           = "TIERED"

  broker_node_group_info {
    instance_type   = "kafka.m7g.large"
    client_subnets  = ["subnet-0a", "subnet-0b", "subnet-0c"]
    security_groups = ["sg-0a"]

    storage_info {
      ebs_storage_info {
        volume_size = 100
      }
    }
  }
}

resource "aws_msk_cluster" "quiet" {
  cluster_name           = "quiet"
  kafka_version          = "3.8.x"
  number_of_broker_nodes = 3

  broker_node_group_info {
    instance_type   = "express.m7g.large"
    client_subnets  = ["subnet-0a", "subnet-0b", "subnet-0c"]
    security_groups = ["sg-0a"]
  }
}
