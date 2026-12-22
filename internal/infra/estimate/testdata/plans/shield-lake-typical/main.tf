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

resource "aws_shield_subscription" "first" {}

# The payer account has a subscription already.
resource "aws_shield_subscription" "second" {}

resource "aws_lb" "web" {
  subnets = ["subnet-0123456789abcdef0", "subnet-0123456789abcdef1"]
}

resource "aws_eip" "bastion" {
  domain = "vpc"
}

resource "aws_route53_zone" "site" {
  name = "example.com"
}

resource "aws_globalaccelerator_accelerator" "edge" {
  name = "edge"
}

resource "aws_shield_protection" "balancer" {
  name         = "balancer"
  resource_arn = aws_lb.web.arn
}

resource "aws_shield_protection" "address" {
  name         = "address"
  resource_arn = "arn:aws:ec2:eu-central-1:123456789012:eip-allocation/${aws_eip.bastion.id}"
}

resource "aws_shield_protection" "distribution" {
  name         = "distribution"
  resource_arn = "arn:aws:cloudfront::123456789012:distribution/E1EXAMPLE"
}

resource "aws_shield_protection" "accelerator" {
  name         = "accelerator"
  resource_arn = aws_globalaccelerator_accelerator.edge.arn
}

resource "aws_shield_protection" "zone" {
  name         = "zone"
  resource_arn = aws_route53_zone.site.arn
}

resource "aws_shield_protection" "classic" {
  name         = "classic"
  resource_arn = "arn:aws:elasticloadbalancing:eu-central-1:123456789012:loadbalancer/classic"
}

resource "aws_elb" "older" {
  subnets = ["subnet-0123456789abcdef0"]

  listener {
    instance_port     = 80
    instance_protocol = "http"
    lb_port           = 80
    lb_protocol       = "http"
  }
}

resource "aws_shield_protection" "named" {
  name         = "named"
  resource_arn = aws_elb.older.arn
}

resource "aws_fms_policy" "web" {
  name = "web"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::ElasticLoadBalancingV2::LoadBalancer"

  security_service_policy_data {
    type = "WAFV2"
    managed_service_data = jsonencode({ type = "WAFV2", preProcessRuleGroups = [], postProcessRuleGroups = [], defaultAction = { type = "ALLOW" }, overrideCustomerWebACLAssociation = false })
  }
}

# A policy for CloudFront has its price outside the Regions.
resource "aws_fms_policy" "edge" {
  name = "edge"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::CloudFront::Distribution"

  security_service_policy_data {
    type = "WAFV2"
    managed_service_data = jsonencode({ type = "WAFV2", preProcessRuleGroups = [], postProcessRuleGroups = [], defaultAction = { type = "ALLOW" }, overrideCustomerWebACLAssociation = false })
  }
}

# The organization subscribes to Shield Advanced, by the usage file.
resource "aws_fms_policy" "included" {
  name = "included"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type_list = ["AWS::ApiGateway::Stage", "AWS::ElasticLoadBalancingV2::LoadBalancer"]

  security_service_policy_data {
    type = "WAFV2"
    managed_service_data = jsonencode({ type = "WAFV2", preProcessRuleGroups = [], postProcessRuleGroups = [], defaultAction = { type = "ALLOW" }, overrideCustomerWebACLAssociation = false })
  }
}

resource "aws_fms_policy" "included_classic" {
  name = "included_classic"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::ElasticLoadBalancingV2::LoadBalancer"

  security_service_policy_data {
    type = "WAF"
    managed_service_data = jsonencode({ type = "WAF", ruleGroups = [], defaultAction = { type = "ALLOW" } })
  }
}

resource "aws_fms_policy" "edge_list" {
  name = "edge_list"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type_list = ["AWS::CloudFront::Distribution"]

  security_service_policy_data {
    type = "WAF"
    managed_service_data = jsonencode({ type = "WAF", ruleGroups = [], defaultAction = { type = "ALLOW" } })
  }
}

resource "aws_fms_policy" "shield" {
  name = "shield"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::ElasticLoadBalancingV2::LoadBalancer"

  security_service_policy_data {
    type = "SHIELD_ADVANCED"
  }
}

resource "aws_fms_policy" "classic" {
  name = "classic"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::ElasticLoadBalancingV2::LoadBalancer"

  security_service_policy_data {
    type = "WAF"
    managed_service_data = jsonencode({ type = "WAF", ruleGroups = [], defaultAction = { type = "ALLOW" } })
  }
}

resource "aws_fms_policy" "groups" {
  name = "groups"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::EC2::Instance"

  security_service_policy_data {
    type = "SECURITY_GROUPS_COMMON"
  }
}

resource "aws_fms_policy" "groups_content" {
  name = "groups_content"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::EC2::SecurityGroup"

  security_service_policy_data {
    type = "SECURITY_GROUPS_CONTENT_AUDIT"
  }
}

resource "aws_fms_policy" "groups_usage" {
  name = "groups_usage"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::EC2::SecurityGroup"

  security_service_policy_data {
    type = "SECURITY_GROUPS_USAGE_AUDIT"
  }
}

resource "aws_fms_policy" "acls" {
  name = "acls"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::EC2::Subnet"

  security_service_policy_data {
    type = "NETWORK_ACL_COMMON"
  }
}

resource "aws_fms_policy" "firewall" {
  name = "firewall"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::EC2::VPC"

  security_service_policy_data {
    type = "NETWORK_FIREWALL"
  }
}

resource "aws_fms_policy" "own_firewall" {
  name = "own_firewall"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::EC2::VPC"

  security_service_policy_data {
    type = "IMPORT_NETWORK_FIREWALL"
  }
}

resource "aws_fms_policy" "names" {
  name = "names"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::EC2::VPC"

  security_service_policy_data {
    type = "DNS_FIREWALL"
  }
}

resource "aws_fms_policy" "other_seller" {
  name = "other_seller"
  exclude_resource_tags = false
  remediation_enabled = false
  resource_type = "AWS::EC2::VPC"

  security_service_policy_data {
    type = "THIRD_PARTY_FIREWALL"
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

resource "aws_securitylake_data_lake" "main" {
  meta_store_manager_role_arn = "arn:aws:iam::123456789012:role/lake"

  configuration {
    region = "eu-central-1"
  }
}

resource "aws_securitylake_aws_log_source" "cloud_trail_mgmt" {
  source {
    regions = ["eu-central-1"]
    source_name = "CLOUD_TRAIL_MGMT"
  }
}

resource "aws_securitylake_aws_log_source" "s3_data" {
  source {
    regions = ["eu-central-1"]
    source_name = "S3_DATA"
  }
}

resource "aws_securitylake_aws_log_source" "lambda_execution" {
  source {
    regions = ["eu-central-1"]
    source_name = "LAMBDA_EXECUTION"
  }
}

resource "aws_securitylake_aws_log_source" "vpc_flow" {
  source {
    regions = ["eu-central-1"]
    source_name = "VPC_FLOW"
  }
}

resource "aws_securitylake_aws_log_source" "route53" {
  source {
    regions = ["eu-central-1"]
    source_name = "ROUTE53"
  }
}

resource "aws_securitylake_aws_log_source" "sh_findings" {
  source {
    regions = ["eu-central-1"]
    source_name = "SH_FINDINGS"
  }
}

resource "aws_securitylake_aws_log_source" "eks_audit" {
  source {
    regions = ["eu-central-1"]
    source_name = "EKS_AUDIT"
  }
}

resource "aws_securitylake_aws_log_source" "waf" {
  source {
    regions = ["eu-central-1", "eu-west-1"]
    source_name = "WAF"
  }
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
