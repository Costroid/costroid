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

resource "terraform_data" "ordered" {
  input = true
}

# The plan does not know whether either keeps its messages in order.
resource "aws_sqs_queue" "jobs" {
  name       = "jobs"
  fifo_queue = terraform_data.ordered.output
}

resource "aws_sns_topic" "alerts" {
  name       = "alerts"
  fifo_topic = terraform_data.ordered.output
}
