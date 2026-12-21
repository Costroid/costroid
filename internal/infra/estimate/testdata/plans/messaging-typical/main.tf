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

resource "aws_sqs_queue" "jobs" {
  name = "jobs"
}

# Its messages carry a group id for each customer.
resource "aws_sqs_queue" "shared" {
  name = "shared"
}

resource "aws_sqs_queue" "payments" {
  name       = "payments.fifo"
  fifo_queue = true
}

resource "aws_sqs_queue" "failed" {
  name = "failed"
}

resource "aws_sns_topic" "alerts" {
  name = "alerts"
}

resource "aws_sns_topic" "orders" {
  name       = "orders.fifo"
  fifo_topic = true
}

resource "aws_sns_topic" "ledger" {
  name       = "ledger.fifo"
  fifo_topic = true

  archive_policy = jsonencode({ MessageRetentionPeriod = "30" })
}
