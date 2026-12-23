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

provider "aws" {
  alias                       = "virginia"
  region                      = "us-east-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

# One event bus sends its logs to three places.
resource "aws_cloudwatch_log_delivery_source" "bus" {
  name         = "bus"
  log_type     = "INFO_LOGS"
  resource_arn = "arn:aws:events:eu-central-1:111122223333:event-bus/orders"
}

resource "aws_cloudwatch_log_delivery_destination" "group" {
  name                      = "group"
  delivery_destination_type = "CWL"

  delivery_destination_configuration {
    destination_resource_arn = "arn:aws:logs:eu-central-1:111122223333:log-group:bus:*"
  }
}

resource "aws_cloudwatch_log_delivery_destination" "bucket" {
  name                      = "bucket"
  delivery_destination_type = "S3"
  output_format             = "parquet"

  delivery_destination_configuration {
    destination_resource_arn = "arn:aws:s3:::bus-logs"
  }
}

resource "aws_cloudwatch_log_delivery_destination" "stream" {
  name                      = "stream"
  delivery_destination_type = "FH"

  delivery_destination_configuration {
    destination_resource_arn = "arn:aws:firehose:eu-central-1:111122223333:deliverystream/bus"
  }
}

# It does not say what kind of place it is.
resource "aws_cloudwatch_log_delivery_destination" "untold" {
  name = "untold"

  delivery_destination_configuration {
    destination_resource_arn = "arn:aws:s3:::more-logs"
  }
}

resource "aws_cloudwatch_log_delivery" "group" {
  delivery_source_name     = aws_cloudwatch_log_delivery_source.bus.name
  delivery_destination_arn = aws_cloudwatch_log_delivery_destination.group.arn
}

# Over 10 TB, in two tiers, and changed to Parquet.
resource "aws_cloudwatch_log_delivery" "bucket" {
  delivery_source_name     = aws_cloudwatch_log_delivery_source.bus.name
  delivery_destination_arn = aws_cloudwatch_log_delivery_destination.bucket.arn
}

resource "aws_cloudwatch_log_delivery" "stream" {
  delivery_source_name     = aws_cloudwatch_log_delivery_source.bus.name
  delivery_destination_arn = aws_cloudwatch_log_delivery_destination.stream.arn
}

resource "aws_cloudwatch_log_delivery" "untold" {
  delivery_source_name     = aws_cloudwatch_log_delivery_source.bus.name
  delivery_destination_arn = aws_cloudwatch_log_delivery_destination.untold.arn
}

# The logs of MediaTailor have prices of their own.
resource "aws_cloudwatch_log_delivery_source" "ads" {
  name         = "ads"
  log_type     = "AD_DECISION_SERVER_LOGS"
  resource_arn = "arn:aws:mediatailor:eu-central-1:111122223333:playbackConfiguration/ads"
}

resource "aws_cloudwatch_log_delivery" "ads" {
  delivery_source_name     = aws_cloudwatch_log_delivery_source.ads.name
  delivery_destination_arn = aws_cloudwatch_log_delivery_destination.stream.arn
}

# CloudFront's logs go to S3 for nothing, and are charged on their way
# elsewhere.
resource "aws_cloudwatch_log_delivery_source" "site" {
  provider     = aws.virginia
  name         = "site"
  log_type     = "ACCESS_LOGS"
  resource_arn = "arn:aws:cloudfront::111122223333:distribution/EXAMPLE"
}

resource "aws_cloudwatch_log_delivery_destination" "site_bucket" {
  provider                  = aws.virginia
  name                      = "site-bucket"
  delivery_destination_type = "S3"

  delivery_destination_configuration {
    destination_resource_arn = "arn:aws:s3:::site-logs"
  }
}

resource "aws_cloudwatch_log_delivery_destination" "site_group" {
  provider                  = aws.virginia
  name                      = "site-group"
  delivery_destination_type = "CWL"

  delivery_destination_configuration {
    destination_resource_arn = "arn:aws:logs:us-east-1:111122223333:log-group:site:*"
  }
}

resource "aws_cloudwatch_log_delivery" "site_bucket" {
  provider                 = aws.virginia
  delivery_source_name     = aws_cloudwatch_log_delivery_source.site.name
  delivery_destination_arn = aws_cloudwatch_log_delivery_destination.site_bucket.arn
}

resource "aws_cloudwatch_log_delivery" "site_group" {
  provider                 = aws.virginia
  delivery_source_name     = aws_cloudwatch_log_delivery_source.site.name
  delivery_destination_arn = aws_cloudwatch_log_delivery_destination.site_group.arn
}
