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

# Its output is not known until the apply, and neither is what hangs on it.
resource "terraform_data" "late" {
  input = "late"
}

resource "aws_guardduty_detector" "late" {
  enable = terraform_data.late.output == "x" ? false : true
}

resource "aws_guardduty_detector" "source" {
  datasources {
    s3_logs {
      enable = terraform_data.late.output == "x" ? false : true
    }
  }
}

resource "aws_guardduty_detector_feature" "status" {
  detector_id = aws_guardduty_detector.late.id
  name = "S3_DATA_EVENTS"
  status = terraform_data.late.output == "x" ? "DISABLED" : "ENABLED"
}

resource "aws_guardduty_detector_feature" "name" {
  detector_id = aws_guardduty_detector.late.id
  name = terraform_data.late.output == "x" ? "EKS_AUDIT_LOGS" : "RUNTIME_MONITORING"
  status = "ENABLED"
}

resource "aws_guardduty_organization_configuration" "late" {
  detector_id = aws_guardduty_detector.late.id
  auto_enable_organization_members = terraform_data.late.output == "x" ? "NONE" : "ALL"
}

resource "aws_securityhub_organization_configuration" "late" {
  auto_enable = terraform_data.late.output == "x" ? false : true
}

resource "aws_inspector2_enabler" "late" {
  account_ids    = ["123456789012"]
  resource_types = [terraform_data.late.output == "x" ? "EC2" : "ECR"]
}

resource "aws_inspector2_organization_configuration" "late" {
  auto_enable {
    ec2 = terraform_data.late.output == "x" ? false : true
    ecr = true
  }
}

resource "aws_macie2_account" "late" {
  status = terraform_data.late.output == "x" ? "PAUSED" : "ENABLED"
}

resource "aws_detective_organization_configuration" "late" {
  auto_enable = terraform_data.late.output == "x" ? false : true
  graph_arn   = "arn:aws:detective:eu-central-1:123456789012:graph:0123456789abcdef0123456789abcdef"
}

resource "aws_shield_protection" "late" {
  name         = "late"
  resource_arn = terraform_data.late.output == "x" ? "arn:aws:elasticloadbalancing:eu-central-1:123456789012:loadbalancer/app/a/0123456789abcdef" : "arn:aws:cloudfront::123456789012:distribution/E1EXAMPLE"
}

resource "aws_fms_policy" "late" {
  name = "late"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::ElasticLoadBalancingV2::LoadBalancer"

  security_service_policy_data {
    type = terraform_data.late.output == "x" ? "WAF" : "WAFV2"
    managed_service_data = jsonencode({ type = "WAFV2", preProcessRuleGroups = [], postProcessRuleGroups = [], defaultAction = { type = "ALLOW" }, overrideCustomerWebACLAssociation = false })
  }
}

resource "aws_fms_policy" "kind" {
  name = "kind"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = terraform_data.late.output == "x" ? "AWS::CloudFront::Distribution" : "AWS::ElasticLoadBalancingV2::LoadBalancer"

  security_service_policy_data {
    type = "WAFV2"
    managed_service_data = jsonencode({ type = "WAFV2", preProcessRuleGroups = [], postProcessRuleGroups = [], defaultAction = { type = "ALLOW" }, overrideCustomerWebACLAssociation = false })
  }
}

resource "aws_securitylake_aws_log_source" "late" {
  source {
    regions     = ["eu-central-1"]
    source_name = terraform_data.late.output == "x" ? "ROUTE53" : "S3_DATA"
  }
}
