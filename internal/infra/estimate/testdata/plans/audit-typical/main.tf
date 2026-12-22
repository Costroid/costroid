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

# The first copy of the management events is free.
resource "aws_cloudtrail" "plain" {
  name           = "plain"
  s3_bucket_name = "example-trail"
}

# A second trail, with data events and both kinds of Insights.
resource "aws_cloudtrail" "data" {
  name           = "data"
  s3_bucket_name = "example-trail"

  event_selector {
    data_resource {
      type   = "AWS::S3::Object"
      values = ["arn:aws:s3"]
    }
  }

  insight_selector {
    insight_type = "ApiCallRateInsight"
  }
}

resource "aws_cloudtrail" "selected" {
  name           = "selected"
  s3_bucket_name = "example-trail"

  advanced_event_selector {
    field_selector {
      field  = "eventCategory"
      equals = ["Data"]
    }
    field_selector {
      field  = "resources.type"
      equals = ["AWS::Lambda::Function"]
    }
  }

  advanced_event_selector {
    field_selector {
      field  = "eventCategory"
      equals = ["NetworkActivity"]
    }
    field_selector {
      field  = "eventSource"
      equals = ["kms.amazonaws.com"]
    }
  }
}

resource "aws_config_configuration_recorder" "changes" {
  name     = "changes"
  role_arn = "arn:aws:iam::123456789012:role/config"
}

# Recorded once a day, but for one type that is recorded as it changes.
resource "aws_config_configuration_recorder" "daily" {
  name     = "daily"
  role_arn = "arn:aws:iam::123456789012:role/config"

  recording_mode {
    recording_frequency = "DAILY"

    recording_mode_override {
      resource_types      = ["AWS::EC2::SecurityGroup"]
      recording_frequency = "CONTINUOUS"
    }
  }
}

resource "aws_config_configuration_recorder" "mixed" {
  name     = "mixed"
  role_arn = "arn:aws:iam::123456789012:role/config"

  recording_mode {
    recording_frequency = "CONTINUOUS"

    recording_mode_override {
      resource_types      = ["AWS::EC2::Instance"]
      recording_frequency = "DAILY"
    }
  }
}

resource "aws_config_delivery_channel" "main" {
  name           = "main"
  s3_bucket_name = "example-config"
}

# One managed rule, and one that runs a function and checks ahead.
resource "aws_config_config_rule" "managed" {
  name = "versioning"

  source {
    owner             = "AWS"
    source_identifier = "S3_BUCKET_VERSIONING_ENABLED"
  }
}

resource "aws_config_config_rule" "custom" {
  name = "custom"

  source {
    owner             = "CUSTOM_LAMBDA"
    source_identifier = "arn:aws:lambda:eu-central-1:123456789012:function:check"
  }

  evaluation_mode {
    mode = "PROACTIVE"
  }
}

resource "aws_config_conformance_pack" "base" {
  name          = "base"
  template_body = "Resources: {}"
}
