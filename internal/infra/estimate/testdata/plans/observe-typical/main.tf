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

# AWS bills at least one editor.
resource "aws_grafana_workspace" "least" {
  name                     = "least"
  account_access_type      = "CURRENT_ACCOUNT"
  authentication_providers = ["AWS_SSO"]
  permission_type          = "SERVICE_MANAGED"
}

# The usage file states its users.
resource "aws_grafana_workspace" "busy" {
  name                     = "busy"
  account_access_type      = "CURRENT_ACCOUNT"
  authentication_providers = ["AWS_SSO"]
  permission_type          = "SERVICE_MANAGED"
}

resource "aws_grafana_workspace_service_account" "deploy" {
  name         = "deploy"
  grafana_role = "EDITOR"
  workspace_id = aws_grafana_workspace.busy.id
}

resource "aws_grafana_license_association" "paid" {
  license_type = "ENTERPRISE"
  workspace_id = aws_grafana_workspace.busy.id
}

resource "aws_grafana_license_association" "trial" {
  license_type = "ENTERPRISE_FREE_TRIAL"
  workspace_id = aws_grafana_workspace.least.id
}

# Past every tier of the samples it takes in.
resource "aws_prometheus_workspace" "large" {
  alias = "large"
}

resource "aws_prometheus_workspace" "quiet" {
  alias = "quiet"
}

resource "aws_prometheus_rule_group_namespace" "alerts" {
  name         = "alerts"
  workspace_id = aws_prometheus_workspace.large.id
  data         = "groups: []"
}

resource "aws_prometheus_scraper" "cluster" {
  scrape_configuration = "global: {}"

  source {
    eks {
      cluster_arn = "arn:aws:eks:eu-central-1:123456789012:cluster/jobs"
      subnet_ids  = ["subnet-0123456789abcdef0"]
    }
  }

  destination {
    amp {
      workspace_arn = "arn:aws:aps:eu-central-1:123456789012:workspace/ws-0123456789abcdef0"
    }
  }
}

# What it collects goes to CloudWatch.
resource "aws_prometheus_scraper" "cloudwatch" {
  scrape_configuration = "global: {}"

  source {
    eks {
      cluster_arn = "arn:aws:eks:eu-central-1:123456789012:cluster/jobs"
      subnet_ids  = ["subnet-0123456789abcdef0"]
    }
  }

  destination {
    cloudwatch {
      dataset_arn = "arn:aws:cloudwatch:eu-central-1:123456789012:dataset/metrics"
    }
  }
}

# Twelve runs an hour.
resource "aws_synthetics_canary" "often" {
  name                 = "often"
  artifact_s3_location = "s3://canaries/"
  execution_role_arn   = "arn:aws:iam::123456789012:role/canary"
  handler              = "check.handler"
  runtime_version      = "syn-nodejs-puppeteer-9.1"
  s3_bucket            = "canaries"
  s3_key               = "check.zip"
  start_canary         = true

  schedule {
    expression = "rate(5 minutes)"
  }
}

# One run an hour.
resource "aws_synthetics_canary" "hourly" {
  name                 = "hourly"
  artifact_s3_location = "s3://canaries/"
  execution_role_arn   = "arn:aws:iam::123456789012:role/canary"
  handler              = "check.handler"
  runtime_version      = "syn-nodejs-puppeteer-9.1"
  s3_bucket            = "canaries"
  s3_key               = "check.zip"
  start_canary         = true

  schedule {
    expression = "rate(1 hour)"
  }
}

# The usage file counts the runs of a cron expression.
resource "aws_synthetics_canary" "cron" {
  name                 = "cron"
  artifact_s3_location = "s3://canaries/"
  execution_role_arn   = "arn:aws:iam::123456789012:role/canary"
  handler              = "check.handler"
  runtime_version      = "syn-nodejs-puppeteer-9.1"
  s3_bucket            = "canaries"
  s3_key               = "check.zip"
  start_canary         = true

  schedule {
    expression = "cron(0 8-18 * * ? *)"
  }
}

# No one says how often a cron expression runs.
resource "aws_synthetics_canary" "uncounted" {
  name                 = "uncounted"
  artifact_s3_location = "s3://canaries/"
  execution_role_arn   = "arn:aws:iam::123456789012:role/canary"
  handler              = "check.handler"
  runtime_version      = "syn-nodejs-puppeteer-9.1"
  s3_bucket            = "canaries"
  s3_key               = "check.zip"
  start_canary         = true

  schedule {
    expression = "cron(0 8 * * ? *)"
  }
}

# It runs once, when it is started.
resource "aws_synthetics_canary" "once" {
  name                 = "once"
  artifact_s3_location = "s3://canaries/"
  execution_role_arn   = "arn:aws:iam::123456789012:role/canary"
  handler              = "check.handler"
  runtime_version      = "syn-nodejs-puppeteer-9.1"
  s3_bucket            = "canaries"
  s3_key               = "check.zip"
  start_canary         = true

  schedule {
    expression = "rate(0 minute)"
  }
}

# The plan does not start it.
resource "aws_synthetics_canary" "stopped" {
  name                 = "stopped"
  artifact_s3_location = "s3://canaries/"
  execution_role_arn   = "arn:aws:iam::123456789012:role/canary"
  handler              = "check.handler"
  runtime_version      = "syn-nodejs-puppeteer-9.1"
  s3_bucket            = "canaries"
  s3_key               = "check.zip"

  schedule {
    expression = "rate(1 minute)"
  }
}

# Its schedule ends after a day.
resource "aws_synthetics_canary" "ending" {
  name                 = "ending"
  artifact_s3_location = "s3://canaries/"
  execution_role_arn   = "arn:aws:iam::123456789012:role/canary"
  handler              = "check.handler"
  runtime_version      = "syn-nodejs-puppeteer-9.1"
  s3_bucket            = "canaries"
  s3_key               = "check.zip"
  start_canary         = true

  schedule {
    expression = "rate(1 minute)"
    duration_in_seconds = 86400
  }
}

resource "terraform_data" "word" {}

# A schedule known at apply.
resource "aws_synthetics_canary" "later" {
  name                 = "later"
  artifact_s3_location = "s3://canaries/"
  execution_role_arn   = "arn:aws:iam::123456789012:role/canary"
  handler              = "check.handler"
  runtime_version      = "syn-nodejs-puppeteer-9.1"
  s3_bucket            = "canaries"
  s3_key               = "check.zip"
  start_canary         = true

  schedule {
    expression = terraform_data.word.id
  }
}
