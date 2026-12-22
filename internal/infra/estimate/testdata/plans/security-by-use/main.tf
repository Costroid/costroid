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

resource "aws_guardduty_malware_protection_plan" "uploads" {
  role = "arn:aws:iam::123456789012:role/guardduty"

  protected_resource {
    s3_bucket {
      bucket_name = "example-uploads"
    }
  }
}

resource "aws_securityhub_account" "main" {}

resource "aws_securityhub_account_v2" "plan" {}

resource "aws_securityhub_organization_configuration" "central" {
  auto_enable           = false
  auto_enable_standards = "NONE"

  organization_configuration {
    configuration_type = "CENTRAL"
  }
}

resource "aws_securityhub_organization_configuration" "local" {
  auto_enable = true
}

resource "aws_inspector2_enabler" "all" {
  account_ids    = ["123456789012"]
  resource_types = ["EC2", "ECR", "LAMBDA", "LAMBDA_CODE", "CODE_REPOSITORY"]
}

resource "aws_inspector2_organization_configuration" "instances" {
  auto_enable {
    ec2 = true
    ecr = false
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
    ec2    = false
    ecr    = false
    lambda = true
  }
}

resource "aws_inspector2_organization_configuration" "code" {
  auto_enable {
    ec2             = false
    ecr             = false
    code_repository = true
  }
}

resource "aws_macie2_account" "main" {}

resource "aws_macie2_member" "team" {
  account_id = "210987654321"
  email      = "team@example.com"
}

resource "aws_macie2_classification_job" "once" {
  job_type = "ONE_TIME"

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

resource "aws_config_organization_managed_rule" "tags" {
  name            = "tags"
  rule_identifier = "REQUIRED_TAGS"
}

resource "aws_config_organization_custom_rule" "own" {
  name                = "own"
  lambda_function_arn = "arn:aws:lambda:eu-central-1:123456789012:function:check"
  trigger_types       = ["ScheduledNotification"]
}

resource "aws_config_organization_custom_policy_rule" "guard" {
  name           = "guard"
  policy_runtime = "guard-2.x.x"
  policy_text    = "rule versioned when resourceType == \"AWS::S3::Bucket\" { configuration.versioning exists }"
  trigger_types  = ["ConfigurationItemChangeNotification"]
}

resource "aws_config_organization_conformance_pack" "baseline" {
  name            = "baseline"
  template_s3_uri = "s3://example-packs/baseline.yaml"
}

resource "aws_macie2_account" "paused" {
  status = "PAUSED"
}

resource "aws_macie2_member" "paused" {
  account_id = "321098765432"
  email      = "paused@example.com"
  status     = "PAUSED"
}

resource "aws_macie2_organization_configuration" "all" {
  auto_enable = true
}

resource "aws_inspector2_enabler" "instances" {
  account_ids    = ["210987654321"]
  resource_types = ["EC2"]
}

resource "aws_securitylake_aws_log_source" "flows" {
  source {
    regions     = ["eu-central-1"]
    source_name = "VPC_FLOW"
  }
}

resource "aws_auditmanager_assessment" "soc2" {
  name         = "soc2"
  framework_id = "a1b2c3d4-0000-4000-8000-000000000000"

  assessment_reports_destination {
    destination      = "s3://example-reports"
    destination_type = "S3"
  }

  roles {
    role_arn  = "arn:aws:iam::123456789012:role/auditor"
    role_type = "PROCESS_OWNER"
  }

  scope {
    aws_accounts {
      id = "123456789012"
    }
  }
}

resource "aws_shield_protection" "balancer" {
  name         = "balancer"
  resource_arn = "arn:aws:elasticloadbalancing:eu-central-1:123456789012:loadbalancer/app/web/0123456789abcdef"
}

resource "aws_shield_protection" "address" {
  name         = "address"
  resource_arn = "arn:aws:ec2:eu-central-1:123456789012:eip-allocation/eipalloc-0123456789abcdef0"
}

resource "aws_shield_protection" "distribution" {
  name         = "distribution"
  resource_arn = "arn:aws:cloudfront::123456789012:distribution/E1EXAMPLE"
}

resource "aws_shield_protection" "accelerator" {
  name         = "accelerator"
  resource_arn = "arn:aws:globalaccelerator::123456789012:accelerator/01234567-89ab-cdef-0123-456789abcdef"
}

resource "aws_shield_protection" "zone" {
  name         = "zone"
  resource_arn = "arn:aws:route53:::hostedzone/Z0123456789EXAMPLE"
}

resource "aws_shield_protection" "unread" {
  name         = "unread"
  resource_arn = "arn:aws:s3:::example"
}
