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

# Its output is not known until the apply.
resource "terraform_data" "late" {
  input = "late"
}

locals {
  definition = jsonencode({
    Schema        = { Name = "CloudWatchLogRule", Version = 1 }
    LogGroupNames = ["/invented/firewall"]
    LogFormat     = "JSON"
    Contribution  = { Keys = ["$.event.src_ip"], Filters = [] }
    AggregateOn   = "Count"
  })
}

resource "aws_cloudwatch_contributor_insight_rule" "sources" {
  rule_name       = "sources"
  rule_state      = "ENABLED"
  rule_definition = local.definition
}

resource "aws_cloudwatch_contributor_insight_rule" "unstated" {
  rule_name       = "unstated"
  rule_definition = local.definition
}

resource "aws_cloudwatch_contributor_insight_rule" "off" {
  rule_name       = "off"
  rule_state      = "DISABLED"
  rule_definition = local.definition
}

resource "aws_cloudwatch_contributor_insight_rule" "late" {
  rule_name       = "late"
  rule_state      = terraform_data.late.output
  rule_definition = local.definition
}
