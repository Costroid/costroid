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

# Its output is not known until the apply, and neither is what hangs on it.
resource "terraform_data" "late" {
  input = "late"
}

resource "aws_kinesisanalyticsv2_application" "started" {
  name                   = "started"
  runtime_environment    = "FLINK-1_20"
  service_execution_role = "arn:aws:iam::111122223333:role/invented"
  start_application      = terraform_data.late.output == "x"
}

resource "aws_kinesisanalyticsv2_application" "runtime" {
  name                   = "runtime"
  runtime_environment    = terraform_data.late.output == "x" ? "FLINK-1_20" : "SQL-1_0"
  service_execution_role = "arn:aws:iam::111122223333:role/invented"
  start_application      = true
}

resource "aws_kinesisanalyticsv2_application" "parallelism" {
  name                   = "parallelism"
  runtime_environment    = "FLINK-1_20"
  service_execution_role = "arn:aws:iam::111122223333:role/invented"
  start_application      = true

  application_configuration {
    application_code_configuration {
      code_content_type = "ZIPFILE"

      code_content {
        s3_content_location {
          bucket_arn = "arn:aws:s3:::invented"
          file_key   = "late.jar"
        }
      }
    }

    flink_application_configuration {
      parallelism_configuration {
        configuration_type  = "CUSTOM"
        parallelism         = length(terraform_data.late.output)
        parallelism_per_kpu = 1
      }
    }
  }
}

resource "aws_kinesisanalyticsv2_application" "sql" {
  name                   = "sql"
  runtime_environment    = "SQL-1_0"
  service_execution_role = "arn:aws:iam::111122223333:role/invented"
  start_application      = true
}
