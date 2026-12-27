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

# 10 parallel tasks at 4 a KPU are 3 KPUs, and one more runs the application.
resource "aws_kinesisanalyticsv2_application" "orders" {
  name                   = "orders"
  runtime_environment    = "FLINK-1_20"
  service_execution_role = "arn:aws:iam::111122223333:role/invented"
  start_application      = true

  application_configuration {
    application_code_configuration {
      code_content_type = "ZIPFILE"

      code_content {
        s3_content_location {
          bucket_arn = "arn:aws:s3:::invented"
          file_key   = "orders.jar"
        }
      }
    }

    flink_application_configuration {
      parallelism_configuration {
        configuration_type   = "CUSTOM"
        auto_scaling_enabled = false
        parallelism          = 10
        parallelism_per_kpu  = 4
      }
    }
  }
}

# It says nothing of its parallelism, which is then 1.
resource "aws_kinesisanalyticsv2_application" "small" {
  name                   = "small"
  runtime_environment    = "FLINK-1_20"
  service_execution_role = "arn:aws:iam::111122223333:role/invented"
  start_application      = true

  application_configuration {
    application_code_configuration {
      code_content_type = "ZIPFILE"

      code_content {
        s3_content_location {
          bucket_arn = "arn:aws:s3:::invented"
          file_key   = "small.jar"
        }
      }
    }
  }
}

# Nothing starts it, and the usage file says that it runs.
resource "aws_kinesisanalyticsv2_application" "by_hand" {
  name                   = "by-hand"
  runtime_environment    = "FLINK-1_20"
  service_execution_role = "arn:aws:iam::111122223333:role/invented"
}

resource "aws_kinesisanalyticsv2_application" "stopped" {
  name                   = "stopped"
  runtime_environment    = "FLINK-1_20"
  service_execution_role = "arn:aws:iam::111122223333:role/invented"
}
