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

# Values that no plan knows before the apply.
resource "terraform_data" "later" {
  input = "later"
}

resource "aws_ssm_parameter" "later" {
  name  = "/app/later"
  type  = "String"
  tier  = terraform_data.later.output
  value = "invented"
}

resource "aws_flow_log" "later" {
  vpc_id               = "vpc-0123456789abcdef0"
  traffic_type         = "ALL"
  log_destination_type = terraform_data.later.output
  log_destination      = "arn:aws:s3:::example-flow-logs"
}

resource "aws_flow_log" "format" {
  vpc_id               = "vpc-0123456789abcdef0"
  traffic_type         = "ALL"
  log_destination_type = "s3"
  log_destination      = "arn:aws:s3:::example-flow-logs"

  destination_options {
    file_format = terraform_data.later.output
  }
}

# The usage file states nothing, so what is billed by use is left out.
resource "aws_flow_log" "unstated" {
  vpc_id               = "vpc-0123456789abcdef0"
  traffic_type         = "ALL"
  log_destination_type = "s3"
  log_destination      = "arn:aws:s3:::example-flow-logs"
}

resource "aws_cloudwatch_metric_stream" "unstated" {
  name          = "unstated"
  role_arn      = "arn:aws:iam::123456789012:role/stream"
  firehose_arn  = "arn:aws:firehose:eu-central-1:123456789012:deliverystream/metrics"
  output_format = "json"
}

resource "aws_cloudtrail" "plain" {
  name           = "plain"
  s3_bucket_name = "example-trail"
}

resource "aws_cloudtrail" "later" {
  name           = "later"
  s3_bucket_name = "example-trail"

  advanced_event_selector {
    field_selector {
      field  = "eventCategory"
      equals = [terraform_data.later.output]
    }
  }
}

# A trail that picks management events alone, in either way of saying so.
resource "aws_cloudtrail" "written" {
  name           = "written"
  s3_bucket_name = "example-trail"

  event_selector {
    read_write_type = "WriteOnly"
  }
}

resource "aws_cloudtrail" "managed" {
  name           = "managed"
  s3_bucket_name = "example-trail"

  advanced_event_selector {
    field_selector {
      field  = "eventCategory"
      equals = ["Management"]
    }
  }

  insight_selector {
    insight_type = "ApiErrorRateInsight"
  }
}

resource "aws_config_configuration_recorder" "later" {
  name     = "later"
  role_arn = "arn:aws:iam::123456789012:role/config"

  recording_mode {
    recording_frequency = terraform_data.later.output
  }
}

resource "aws_config_config_rule" "later" {
  name = "later"

  source {
    owner             = "AWS"
    source_identifier = "S3_BUCKET_VERSIONING_ENABLED"
  }

  evaluation_mode {
    mode = terraform_data.later.output
  }
}

resource "aws_config_config_rule" "detective" {
  name = "detective"

  source {
    owner             = "AWS"
    source_identifier = "S3_BUCKET_VERSIONING_ENABLED"
  }

  evaluation_mode {
    mode = "DETECTIVE"
  }
}
