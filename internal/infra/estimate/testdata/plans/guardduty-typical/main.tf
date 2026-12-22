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

# A new detector with no feature of its own: every plan but Runtime Monitoring is on.
resource "aws_guardduty_detector" "whole" {}

# The deprecated block turns two plans off.
resource "aws_guardduty_detector" "older" {
  datasources {
    s3_logs {
      enable = false
    }
    kubernetes {
      audit_logs {
        enable = true
      }
    }
    malware_protection {
      scan_ec2_instance_with_findings {
        ebs_volumes {
          enable = false
        }
      }
    }
  }
}

# AWS bills nothing for a suspended detector.
resource "aws_guardduty_detector" "suspended" {
  enable = false
}

# Its plans are resources of their own.
resource "aws_guardduty_detector" "main" {}

resource "aws_guardduty_detector_feature" "s3_data_events" {
  detector_id = aws_guardduty_detector.main.id
  name = "S3_DATA_EVENTS"
  status = "ENABLED"
}

resource "aws_guardduty_detector_feature" "eks_audit_logs" {
  detector_id = aws_guardduty_detector.main.id
  name = "EKS_AUDIT_LOGS"
  status = "ENABLED"
}

resource "aws_guardduty_detector_feature" "ebs_malware_protection" {
  detector_id = aws_guardduty_detector.main.id
  name = "EBS_MALWARE_PROTECTION"
  status = "ENABLED"
}

resource "aws_guardduty_detector_feature" "lambda_network_logs" {
  detector_id = aws_guardduty_detector.main.id
  name = "LAMBDA_NETWORK_LOGS"
  status = "ENABLED"
}

resource "aws_guardduty_detector_feature" "runtime_monitoring" {
  detector_id = aws_guardduty_detector.main.id
  name = "RUNTIME_MONITORING"
  status = "ENABLED"
}

resource "aws_guardduty_detector_feature" "ai_protection" {
  detector_id = aws_guardduty_detector.main.id
  name = "AI_PROTECTION"
  status = "ENABLED"
}

resource "aws_guardduty_detector_feature" "ai_analyst" {
  detector_id = aws_guardduty_detector.main.id
  name = "AI_ANALYST"
  status = "ENABLED"
}

# The watch over the data in a database has a price of its own.
resource "aws_guardduty_detector_feature" "databases" {
  detector_id = aws_guardduty_detector.main.id
  name = "RDS_LOGIN_EVENTS"
  status = "ENABLED"

  additional_configuration {
    name   = "RDS_DATA_RISK"
    status = "ENABLED"
  }
}

resource "aws_guardduty_detector_feature" "off" {
  detector_id = aws_guardduty_detector.suspended.id
  name = "S3_DATA_EVENTS"
  status = "DISABLED"
}

resource "aws_guardduty_member" "team" {
  account_id = "210987654321"
  detector_id = aws_guardduty_detector.main.id
  email = "team@example.com"
}

# The older plan for EKS nodes alone.
resource "aws_guardduty_detector_feature" "nodes" {
  detector_id = aws_guardduty_detector.main.id
  name = "EKS_RUNTIME_MONITORING"
  status = "ENABLED"
}

resource "aws_guardduty_detector_feature" "data_risk_off" {
  detector_id = aws_guardduty_detector.main.id
  name = "RDS_LOGIN_EVENTS"
  status = "ENABLED"

  additional_configuration {
    name   = "RDS_DATA_RISK"
    status = "DISABLED"
  }
}

resource "aws_guardduty_member_detector_feature" "s3_data_events" {
  account_id = "210987654321"
  detector_id = aws_guardduty_detector.main.id
  name = "S3_DATA_EVENTS"
  status = "ENABLED"
}

resource "aws_guardduty_member_detector_feature" "eks_audit_logs" {
  account_id = "210987654321"
  detector_id = aws_guardduty_detector.main.id
  name = "EKS_AUDIT_LOGS"
  status = "ENABLED"
}

resource "aws_guardduty_member_detector_feature" "ebs_malware_protection" {
  account_id = "210987654321"
  detector_id = aws_guardduty_detector.main.id
  name = "EBS_MALWARE_PROTECTION"
  status = "ENABLED"
}

resource "aws_guardduty_member_detector_feature" "rds_login_events" {
  account_id = "210987654321"
  detector_id = aws_guardduty_detector.main.id
  name = "RDS_LOGIN_EVENTS"
  status = "ENABLED"

  additional_configuration {
    name = "RDS_DATA_RISK"
    status = "ENABLED"
  }
}

resource "aws_guardduty_member_detector_feature" "lambda_network_logs" {
  account_id = "210987654321"
  detector_id = aws_guardduty_detector.main.id
  name = "LAMBDA_NETWORK_LOGS"
  status = "ENABLED"
}

resource "aws_guardduty_member_detector_feature" "eks_runtime_monitoring" {
  account_id = "210987654321"
  detector_id = aws_guardduty_detector.main.id
  name = "EKS_RUNTIME_MONITORING"
  status = "ENABLED"
}

resource "aws_guardduty_member_detector_feature" "runtime_monitoring" {
  account_id = "210987654321"
  detector_id = aws_guardduty_detector.main.id
  name = "RUNTIME_MONITORING"
  status = "ENABLED"
}

resource "aws_guardduty_member_detector_feature" "ai_protection" {
  account_id = "210987654321"
  detector_id = aws_guardduty_detector.main.id
  name = "AI_PROTECTION"
  status = "ENABLED"
}

resource "aws_guardduty_member_detector_feature" "off" {
  account_id = "210987654321"
  detector_id = aws_guardduty_detector.main.id
  name = "S3_DATA_EVENTS"
  status = "DISABLED"
}

resource "aws_guardduty_organization_configuration" "all" {
  detector_id = aws_guardduty_detector.main.id
  auto_enable_organization_members = "ALL"
}

resource "aws_guardduty_organization_configuration" "older" {
  detector_id = aws_guardduty_detector.older.id
  auto_enable_organization_members = "NEW"

  datasources {
    s3_logs {
      auto_enable = true
    }
  }
}

resource "aws_guardduty_organization_configuration" "none" {
  detector_id = aws_guardduty_detector.older.id
  auto_enable_organization_members = "NONE"
}

resource "aws_guardduty_organization_configuration_feature" "s3_data_events" {
  detector_id = aws_guardduty_detector.main.id
  name = "S3_DATA_EVENTS"
  auto_enable = "ALL"
}

resource "aws_guardduty_organization_configuration_feature" "eks_audit_logs" {
  detector_id = aws_guardduty_detector.main.id
  name = "EKS_AUDIT_LOGS"
  auto_enable = "ALL"
}

resource "aws_guardduty_organization_configuration_feature" "ebs_malware_protection" {
  detector_id = aws_guardduty_detector.main.id
  name = "EBS_MALWARE_PROTECTION"
  auto_enable = "ALL"
}

resource "aws_guardduty_organization_configuration_feature" "rds_login_events" {
  detector_id = aws_guardduty_detector.main.id
  name = "RDS_LOGIN_EVENTS"
  auto_enable = "ALL"

  additional_configuration {
    name = "RDS_DATA_RISK"
    auto_enable = "NEW"
  }
}

resource "aws_guardduty_organization_configuration_feature" "lambda_network_logs" {
  detector_id = aws_guardduty_detector.main.id
  name = "LAMBDA_NETWORK_LOGS"
  auto_enable = "ALL"
}

resource "aws_guardduty_organization_configuration_feature" "eks_runtime_monitoring" {
  detector_id = aws_guardduty_detector.main.id
  name = "EKS_RUNTIME_MONITORING"
  auto_enable = "ALL"
}

resource "aws_guardduty_organization_configuration_feature" "runtime_monitoring" {
  detector_id = aws_guardduty_detector.main.id
  name = "RUNTIME_MONITORING"
  auto_enable = "ALL"
}

resource "aws_guardduty_organization_configuration_feature" "ai_protection" {
  detector_id = aws_guardduty_detector.main.id
  name = "AI_PROTECTION"
  auto_enable = "NEW"
}

resource "aws_guardduty_organization_configuration_feature" "none" {
  detector_id = aws_guardduty_detector.main.id
  name = "RUNTIME_MONITORING"
  auto_enable = "NONE"
}

resource "aws_guardduty_malware_protection_plan" "uploads" {
  role = "arn:aws:iam::123456789012:role/guardduty"

  protected_resource {
    s3_bucket {
      bucket_name = "example-uploads"
    }
  }
}
