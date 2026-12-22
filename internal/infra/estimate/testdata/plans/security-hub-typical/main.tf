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

resource "aws_securityhub_account" "main" {
  enable_default_standards = false
}

# The Essentials plan, with its additions in the usage file.
resource "aws_securityhub_account_v2" "plan" {}

resource "aws_securityhub_member" "team" {
  account_id = "210987654321"
}

resource "aws_securityhub_organization_configuration" "local" {
  auto_enable = true
}

resource "aws_securityhub_organization_configuration" "central" {
  auto_enable           = false
  auto_enable_standards = "NONE"

  organization_configuration {
    configuration_type = "CENTRAL"
  }
}

resource "aws_securityhub_organization_configuration" "none" {
  auto_enable = false
}

resource "aws_inspector2_enabler" "all" {
  account_ids    = ["123456789012"]
  resource_types = ["EC2", "ECR", "LAMBDA", "LAMBDA_CODE", "CODE_REPOSITORY"]
}

resource "aws_inspector2_enabler" "images" {
  account_ids    = ["210987654321"]
  resource_types = ["ECR"]
}

resource "aws_inspector2_organization_configuration" "new" {
  auto_enable {
    ec2         = true
    ecr         = false
    lambda      = true
    lambda_code = true
    code_repository = true
  }
}

resource "aws_inspector2_organization_configuration" "images" {
  auto_enable {
    ec2 = false
    ecr = true
  }
}

resource "aws_inspector2_organization_configuration" "functions" {
  auto_enable {
    ec2 = false
    ecr = false
    lambda = true
  }
}

resource "aws_inspector2_organization_configuration" "code" {
  auto_enable {
    ec2 = false
    ecr = false
    code_repository = true
  }
}

resource "aws_inspector2_organization_configuration" "none" {
  auto_enable {
    ec2 = false
    ecr = false
  }
}

resource "aws_macie2_account" "main" {}

resource "aws_macie2_account" "paused" {
  status = "PAUSED"
}

resource "aws_macie2_member" "team" {
  account_id = "210987654321"
  email = "team@example.com"
}

resource "aws_macie2_member" "paused" {
  account_id = "321098765432"
  email = "paused@example.com"
  status = "PAUSED"
}

resource "aws_macie2_organization_configuration" "all" {
  auto_enable = true
}

resource "aws_macie2_organization_configuration" "none" {
  auto_enable = false
}

resource "aws_macie2_classification_job" "weekly" {
  job_type = "SCHEDULED"

  schedule_frequency {
    weekly_schedule = "MONDAY"
  }

  s3_job_definition {
    bucket_definitions {
      account_id = "123456789012"
      buckets    = ["example-uploads"]
    }
  }
}

resource "aws_detective_graph" "main" {}

resource "aws_detective_member" "team" {
  account_id    = "210987654321"
  email_address = "team@example.com"
  graph_arn     = aws_detective_graph.main.graph_arn
}

resource "aws_detective_organization_configuration" "all" {
  auto_enable = true
  graph_arn   = aws_detective_graph.main.graph_arn
}

resource "aws_detective_organization_configuration" "none" {
  auto_enable = false
  graph_arn   = aws_detective_graph.main.graph_arn
}
