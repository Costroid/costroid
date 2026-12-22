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

# Four shards that keep their records for thirty days, each with two metrics
# of its own.
resource "aws_kinesis_stream" "orders" {
  name                = "orders"
  shard_count         = 4
  retention_period    = 720
  shard_level_metrics = ["IncomingBytes", "IteratorAgeMilliseconds"]

  stream_mode_details {
    stream_mode = "PROVISIONED"
  }
}

resource "aws_kinesis_stream_consumer" "billing" {
  name       = "billing"
  stream_arn = aws_kinesis_stream.orders.arn
}

# Every metric, and records kept for three days.
resource "aws_kinesis_stream" "audit" {
  name                = "audit"
  shard_count         = 2
  retention_period    = 72
  shard_level_metrics = ["ALL"]
}

resource "aws_kinesis_stream" "clicks" {
  name             = "clicks"
  retention_period = 8760

  stream_mode_details {
    stream_mode = "ON_DEMAND"
  }
}

# Records kept for exactly a week pay by the shard, and nothing by the GB.
resource "aws_kinesis_stream" "week" {
  name                = "week"
  shard_count         = 1
  retention_period    = 168
  shard_level_metrics = ["IncomingRecords"]
}

resource "aws_kinesis_stream" "carts" {
  name             = "carts"
  shard_count      = 1
  retention_period = 25
}

resource "aws_kinesis_stream_consumer" "search" {
  name       = "search"
  stream_arn = aws_kinesis_stream.clicks.arn
}

# Its stream is not in the plan, so the usage file states the shards.
resource "aws_kinesis_stream_consumer" "partner" {
  name       = "partner"
  stream_arn = "arn:aws:kinesis:eu-central-1:123456789012:stream/partner"
}

# Parquet files, one folder for each customer.
resource "aws_kinesis_firehose_delivery_stream" "orders" {
  name        = "orders"
  destination = "extended_s3"

  kinesis_source_configuration {
    kinesis_stream_arn = aws_kinesis_stream.orders.arn
    role_arn           = "arn:aws:iam::123456789012:role/streams"
  }

  extended_s3_configuration {
    role_arn            = "arn:aws:iam::123456789012:role/streams"
    bucket_arn          = "arn:aws:s3:::records"
    prefix              = "customer=!{partitionKeyFromQuery:customer}/"
    error_output_prefix = "errors/"
    buffering_size      = 64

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
    }

    data_format_conversion_configuration {
      input_format_configuration {
        deserializer {
          open_x_json_ser_de {}
        }
      }

      output_format_configuration {
        serializer {
          parquet_ser_de {}
        }
      }

      schema_configuration {
        database_name = "orders"
        role_arn      = "arn:aws:iam::123456789012:role/streams"
        table_name    = "orders"
      }
    }
  }
}

# Logs that AWS services send and logs the stream decompresses, past the first
# tier.
resource "aws_kinesis_firehose_delivery_stream" "logs" {
  name        = "logs"
  destination = "extended_s3"

  extended_s3_configuration {
    role_arn   = "arn:aws:iam::123456789012:role/streams"
    bucket_arn = "arn:aws:s3:::records"

    processing_configuration {
      enabled = true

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

resource "aws_kinesis_firehose_delivery_stream" "events" {
  name        = "events"
  destination = "extended_s3"

  msk_source_configuration {
    msk_cluster_arn = aws_msk_cluster.events.arn
    topic_name      = "orders"

    authentication_configuration {
      connectivity = "PRIVATE"
      role_arn     = "arn:aws:iam::123456789012:role/streams"
    }
  }

  extended_s3_configuration {
    role_arn   = "arn:aws:iam::123456789012:role/streams"
    bucket_arn = "arn:aws:s3:::records"
  }
}

resource "aws_kinesis_firehose_delivery_stream" "tables" {
  name        = "tables"
  destination = "iceberg"

  iceberg_configuration {
    role_arn    = "arn:aws:iam::123456789012:role/streams"
    catalog_arn = "arn:aws:glue:eu-central-1:123456789012:catalog"

    processing_configuration {
      enabled = true

      processors {
        type = "Lambda"

        parameters {
          parameter_name  = "LambdaArn"
          parameter_value = "arn:aws:lambda:eu-central-1:123456789012:function:enrich:$LATEST"
        }
      }
    }

    s3_configuration {
      role_arn   = "arn:aws:iam::123456789012:role/streams"
      bucket_arn = "arn:aws:s3:::records"
    }
  }
}

resource "aws_kinesis_firehose_delivery_stream" "tables_orders" {
  name        = "tables_orders"
  destination = "iceberg"

  kinesis_source_configuration {
    kinesis_stream_arn = aws_kinesis_stream.orders.arn
    role_arn           = "arn:aws:iam::123456789012:role/streams"
  }

  iceberg_configuration {
    role_arn    = "arn:aws:iam::123456789012:role/streams"
    catalog_arn = "arn:aws:glue:eu-central-1:123456789012:catalog"

    s3_configuration {
      role_arn   = "arn:aws:iam::123456789012:role/streams"
      bucket_arn = "arn:aws:s3:::records"
    }
  }
}

resource "aws_kinesis_firehose_delivery_stream" "tables_events" {
  name        = "tables_events"
  destination = "iceberg"

  msk_source_configuration {
    msk_cluster_arn = aws_msk_cluster.events.arn
    topic_name      = "orders"

    authentication_configuration {
      connectivity = "PRIVATE"
      role_arn     = "arn:aws:iam::123456789012:role/streams"
    }
  }

  iceberg_configuration {
    role_arn    = "arn:aws:iam::123456789012:role/streams"
    catalog_arn = "arn:aws:glue:eu-central-1:123456789012:catalog"

    s3_configuration {
      role_arn   = "arn:aws:iam::123456789012:role/streams"
      bucket_arn = "arn:aws:s3:::records"
    }
  }
}

resource "aws_kinesis_firehose_delivery_stream" "warehouse" {
  name        = "warehouse"
  destination = "snowflake"

  snowflake_configuration {
    account_url = "https://example.snowflakecomputing.com"
    user        = "loader"
    private_key = "invented"
    database    = "orders"
    schema      = "public"
    table       = "orders"
    role_arn    = "arn:aws:iam::123456789012:role/streams"

    s3_configuration {
      role_arn   = "arn:aws:iam::123456789012:role/streams"
      bucket_arn = "arn:aws:s3:::records"
    }
  }
}

resource "aws_kinesis_firehose_delivery_stream" "warehouse_orders" {
  name        = "warehouse_orders"
  destination = "snowflake"

  kinesis_source_configuration {
    kinesis_stream_arn = aws_kinesis_stream.orders.arn
    role_arn           = "arn:aws:iam::123456789012:role/streams"
  }

  snowflake_configuration {
    account_url = "https://example.snowflakecomputing.com"
    user        = "loader"
    private_key = "invented"
    database    = "orders"
    schema      = "public"
    table       = "orders"
    role_arn    = "arn:aws:iam::123456789012:role/streams"

    s3_configuration {
      role_arn   = "arn:aws:iam::123456789012:role/streams"
      bucket_arn = "arn:aws:s3:::records"
    }
  }
}

resource "aws_subnet" "a" {
  vpc_id            = "vpc-0a"
  cidr_block        = "10.0.1.0/24"
  availability_zone = "eu-central-1a"
}

resource "aws_subnet" "b" {
  vpc_id            = "vpc-0a"
  cidr_block        = "10.0.2.0/24"
  availability_zone = "eu-central-1b"
}

resource "aws_kinesis_firehose_delivery_stream" "search" {
  name        = "search"
  destination = "opensearch"

  opensearch_configuration {
    domain_arn = "arn:aws:es:eu-central-1:123456789012:domain/orders"
    role_arn   = "arn:aws:iam::123456789012:role/streams"
    index_name = "orders"

    vpc_config {
      subnet_ids         = [aws_subnet.a.id, aws_subnet.b.id]
      security_group_ids = ["sg-0a"]
      role_arn           = "arn:aws:iam::123456789012:role/streams"
    }

    s3_configuration {
      role_arn   = "arn:aws:iam::123456789012:role/streams"
      bucket_arn = "arn:aws:s3:::records"
    }
  }
}

resource "aws_kinesis_firehose_delivery_stream" "older" {
  name        = "older"
  destination = "elasticsearch"

  elasticsearch_configuration {
    domain_arn = "arn:aws:es:eu-central-1:123456789012:domain/older"
    role_arn   = "arn:aws:iam::123456789012:role/streams"
    index_name = "orders"

    vpc_config {
      subnet_ids         = ["subnet-0a", "subnet-0b", "subnet-0c"]
      security_group_ids = ["sg-0a"]
      role_arn           = "arn:aws:iam::123456789012:role/streams"
    }

    s3_configuration {
      role_arn   = "arn:aws:iam::123456789012:role/streams"
      bucket_arn = "arn:aws:s3:::records"
    }
  }
}

resource "aws_kinesis_firehose_delivery_stream" "docs" {
  name        = "docs"
  destination = "opensearchserverless"

  opensearchserverless_configuration {
    collection_endpoint = "https://docs.eu-central-1.aoss.amazonaws.com"
    role_arn            = "arn:aws:iam::123456789012:role/streams"
    index_name          = "orders"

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

# Brokers with 300 MiB/s each, a low-cost tier and two ways to sign in from
# other VPCs.
resource "aws_msk_cluster" "events" {
  cluster_name           = "events"
  kafka_version          = "3.8.x"
  number_of_broker_nodes = 3
  storage_mode           = "TIERED"
  enhanced_monitoring    = "PER_BROKER"

  broker_node_group_info {
    instance_type   = "kafka.m5.4xlarge"
    client_subnets  = ["subnet-0a", "subnet-0b", "subnet-0c"]
    security_groups = ["sg-0a"]

    connectivity_info {
      vpc_connectivity {
        client_authentication {
          tls = true

          sasl {
            iam   = false
            scram = true
          }
        }
      }
    }

    storage_info {
      ebs_storage_info {
        volume_size = 1000

        provisioned_throughput {
          enabled           = true
          volume_throughput = 300
        }
      }
    }
  }
}

resource "aws_msk_cluster" "express" {
  cluster_name           = "express"
  kafka_version          = "3.8.x"
  number_of_broker_nodes = 3

  broker_node_group_info {
    instance_type   = "express.m7g.large"
    client_subnets  = ["subnet-0a", "subnet-0b", "subnet-0c"]
    security_groups = ["sg-0a"]
  }
}

resource "aws_msk_cluster" "partners" {
  cluster_name           = "partners"
  kafka_version          = "3.8.x"
  number_of_broker_nodes = 2

  broker_node_group_info {
    instance_type   = "kafka.m7g.large"
    client_subnets  = ["subnet-0a", "subnet-0b", "subnet-0c"]
    security_groups = ["sg-0a"]

    connectivity_info {
      vpc_connectivity {
        client_authentication {
          sasl {
            iam = true
          }
        }
      }
    }

    storage_info {
      ebs_storage_info {
        volume_size = 200
      }
    }
  }
}

resource "aws_msk_cluster" "newer" {
  cluster_name           = "newer"
  kafka_version          = "3.8.x"
  number_of_broker_nodes = 3
  enhanced_monitoring    = "DEFAULT"

  broker_node_group_info {
    instance_type   = "express.m8g.large"
    client_subnets  = ["subnet-0a", "subnet-0b", "subnet-0c"]
    security_groups = ["sg-0a"]
  }
}

resource "aws_msk_serverless_cluster" "small" {
  cluster_name = "small"

  vpc_config {
    subnet_ids = ["subnet-0a", "subnet-0b"]
  }

  client_authentication {
    sasl {
      iam {
        enabled = true
      }
    }
  }
}

resource "aws_mskconnect_connector" "sink" {
  name                 = "sink"
  kafkaconnect_version = "3.7.x"

  capacity {
    provisioned_capacity {
      mcu_count    = 2
      worker_count = 3
    }
  }

  connector_configuration = {
    "connector.class" = "io.confluent.connect.s3.S3SinkConnector"
    "tasks.max"       = "2"
  }

  kafka_cluster {
    apache_kafka_cluster {
      bootstrap_servers = "b-1.events.example:9098"

      vpc {
        security_groups = ["sg-0a"]
        subnets         = ["subnet-0a", "subnet-0b"]
      }
    }
  }

  kafka_cluster_client_authentication {
    authentication_type = "IAM"
  }

  kafka_cluster_encryption_in_transit {
    encryption_type = "TLS"
  }

  plugin {
    custom_plugin {
      arn      = "arn:aws:kafkaconnect:eu-central-1:123456789012:custom-plugin/s3/11111111-2222-3333-4444-555555555555-1"
      revision = 1
    }
  }

  service_execution_role_arn = "arn:aws:iam::123456789012:role/streams"
}

resource "aws_mskconnect_connector" "source" {
  name                 = "source"
  kafkaconnect_version = "3.7.x"

  capacity {
    autoscaling {
      min_worker_count = 2
      max_worker_count = 6

      scale_in_policy {
        cpu_utilization_percentage = 20
      }

      scale_out_policy {
        cpu_utilization_percentage = 80
      }
    }
  }

  connector_configuration = {
    "connector.class" = "io.confluent.connect.s3.S3SinkConnector"
    "tasks.max"       = "2"
  }

  kafka_cluster {
    apache_kafka_cluster {
      bootstrap_servers = "b-1.events.example:9098"

      vpc {
        security_groups = ["sg-0a"]
        subnets         = ["subnet-0a", "subnet-0b"]
      }
    }
  }

  kafka_cluster_client_authentication {
    authentication_type = "IAM"
  }

  kafka_cluster_encryption_in_transit {
    encryption_type = "TLS"
  }

  plugin {
    custom_plugin {
      arn      = "arn:aws:kafkaconnect:eu-central-1:123456789012:custom-plugin/s3/11111111-2222-3333-4444-555555555555-1"
      revision = 1
    }
  }

  service_execution_role_arn = "arn:aws:iam::123456789012:role/streams"
}

resource "aws_mskconnect_connector" "mirror" {
  name                 = "mirror"
  kafkaconnect_version = "3.7.x"

  capacity {
    autoscaling {
      mcu_count        = 4
      min_worker_count = 1
      max_worker_count = 3
    }
  }

  connector_configuration = {
    "connector.class" = "io.confluent.connect.s3.S3SinkConnector"
    "tasks.max"       = "2"
  }

  kafka_cluster {
    apache_kafka_cluster {
      bootstrap_servers = "b-1.events.example:9098"

      vpc {
        security_groups = ["sg-0a"]
        subnets         = ["subnet-0a", "subnet-0b"]
      }
    }
  }

  kafka_cluster_client_authentication {
    authentication_type = "IAM"
  }

  kafka_cluster_encryption_in_transit {
    encryption_type = "TLS"
  }

  plugin {
    custom_plugin {
      arn      = "arn:aws:kafkaconnect:eu-central-1:123456789012:custom-plugin/s3/11111111-2222-3333-4444-555555555555-1"
      revision = 1
    }
  }

  service_execution_role_arn = "arn:aws:iam::123456789012:role/streams"
}

resource "aws_msk_replicator" "standby" {
  replicator_name            = "standby"
  service_execution_role_arn = "arn:aws:iam::123456789012:role/streams"

  kafka_cluster {
    amazon_msk_cluster {
      msk_cluster_arn = aws_msk_cluster.events.arn
    }

    vpc_config {
      subnet_ids = ["subnet-0a", "subnet-0b"]
    }
  }

  kafka_cluster {
    amazon_msk_cluster {
      msk_cluster_arn = aws_msk_cluster.express.arn
    }

    vpc_config {
      subnet_ids = ["subnet-0a", "subnet-0b"]
    }
  }

  replication_info_list {
    source_kafka_cluster_arn = aws_msk_cluster.events.arn
    target_kafka_cluster_arn = aws_msk_cluster.express.arn
    target_compression_type  = "NONE"

    topic_replication {
      topics_to_replicate = [".*"]
    }

    consumer_group_replication {
      consumer_groups_to_replicate = [".*"]
    }
  }
}
