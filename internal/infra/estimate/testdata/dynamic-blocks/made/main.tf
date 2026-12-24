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

variable "volumes" {
  default = { "/dev/sdf" = 1000 }
}

variable "indexes" {
  default = { by_customer = { read = 400, write = 200 } }
}

variable "rules" {
  default = ["AWSManagedRulesCommonRuleSet", "AWSManagedRulesKnownBadInputsRuleSet", "AWSManagedRulesSQLiRuleSet", "AWSManagedRulesLinuxRuleSet", "AWSManagedRulesUnixRuleSet"]
}

resource "aws_instance" "web" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = "subnet-00000000000000000"
  root_block_device {
    volume_size = 8
    volume_type = "gp3"
  }
  dynamic "ebs_block_device" {
    for_each = var.volumes
    content {
      device_name = ebs_block_device.key
      volume_size = ebs_block_device.value
      volume_type = "gp3"
    }
  }
}

resource "aws_dynamodb_table" "orders" {
  name           = "orders"
  billing_mode   = "PROVISIONED"
  hash_key       = "id"
  read_capacity  = 100
  write_capacity = 50
  attribute {
    name = "id"
    type = "S"
  }
  attribute {
    name = "by_customer"
    type = "S"
  }
  dynamic "global_secondary_index" {
    for_each = var.indexes
    content {
      name            = global_secondary_index.key
      hash_key        = global_secondary_index.key
      projection_type = "ALL"
      read_capacity   = global_secondary_index.value.read
      write_capacity  = global_secondary_index.value.write
    }
  }
}

resource "aws_wafv2_web_acl" "site" {
  name  = "site"
  scope = "REGIONAL"
  default_action {
    allow {}
  }
  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "site"
    sampled_requests_enabled   = false
  }
  dynamic "rule" {
    for_each = var.rules
    content {
      name     = rule.value
      priority = rule.key
      override_action {
        none {}
      }
      statement {
        managed_rule_group_statement {
          name        = rule.value
          vendor_name = "AWS"
        }
      }
      visibility_config {
        cloudwatch_metrics_enabled = false
        metric_name                = rule.value
        sampled_requests_enabled   = false
      }
    }
  }
}
