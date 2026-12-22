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

resource "aws_sesv2_email_identity" "shop" {
  email_identity         = "shop.example.com"
  configuration_set_name = aws_sesv2_configuration_set.shop.configuration_set_name
}

resource "aws_ses_domain_identity" "news" {
  domain = "news.example.com"
}

resource "aws_ses_domain_dkim" "news" {
  domain = aws_ses_domain_identity.news.domain
}

# No usage is stated for this one, so its price is.
resource "aws_ses_email_identity" "person" {
  email = "person@example.com"
}

resource "aws_ses_email_identity" "team" {
  email = "team@example.com"
}

resource "aws_sesv2_configuration_set" "shop" {
  configuration_set_name = "shop"
}

# Reputation metrics are custom metrics of CloudWatch.
resource "aws_sesv2_configuration_set" "watched" {
  configuration_set_name = "watched"

  reputation_options {
    reputation_metrics_enabled = true
  }
}

resource "aws_sesv2_configuration_set_event_destination" "bounces" {
  configuration_set_name = aws_sesv2_configuration_set.shop.configuration_set_name
  event_destination_name = "bounces"

  event_destination {
    enabled              = true
    matching_event_types = ["BOUNCE"]

    sns_destination {
      topic_arn = "arn:aws:sns:eu-central-1:123456789012:bounces"
    }
  }
}

# A standard pool is free, and the address in it is not.
resource "aws_sesv2_dedicated_ip_pool" "standard" {
  pool_name = "standard"
}

resource "aws_sesv2_dedicated_ip_assignment" "first" {
  ip                    = "192.0.2.10"
  destination_pool_name = aws_sesv2_dedicated_ip_pool.standard.pool_name
}

resource "aws_sesv2_dedicated_ip_pool" "managed" {
  pool_name    = "managed"
  scaling_mode = "MANAGED"
}

resource "aws_sesv2_dedicated_ip_pool" "quiet" {
  pool_name    = "quiet"
  scaling_mode = "MANAGED"
}

resource "aws_sesv2_account_vdm_attributes" "all" {
  vdm_enabled = "ENABLED"
}

resource "aws_sesv2_tenant" "one" {
  tenant_name = "one"
}

resource "aws_sesv2_tenant" "two" {
  tenant_name = "two"
}

resource "aws_sesv2_multi_region_endpoint" "both" {
  endpoint_name = "both"

  details {
    routes_details {
      region = "eu-west-1"
    }
  }
}

resource "aws_ses_receipt_rule" "inbox" {
  name          = "inbox"
  rule_set_name = "main"
  recipients    = ["orders@example.com"]
  enabled       = true

  s3_action {
    bucket_name = "example-mail"
    position    = 1
  }
}

# A rule that is off receives nothing.
resource "aws_ses_receipt_rule" "off" {
  name          = "off"
  rule_set_name = "main"
  enabled       = false
}
