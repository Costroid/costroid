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

resource "aws_networkfirewall_firewall_policy" "plain" {
  name = "plain"

  firewall_policy {
    stateless_default_actions          = ["aws:forward_to_sfe"]
    stateless_fragment_default_actions = ["aws:forward_to_sfe"]
  }
}

resource "aws_networkfirewall_firewall_policy" "inspecting" {
  name = "inspecting"

  firewall_policy {
    stateless_default_actions          = ["aws:forward_to_sfe"]
    stateless_fragment_default_actions = ["aws:forward_to_sfe"]
    tls_inspection_configuration_arn   = "arn:aws:network-firewall:eu-central-1:111111111111:tls-configuration/web"
  }
}

resource "aws_networkfirewall_firewall" "edge" {
  name                = "edge"
  firewall_policy_arn = aws_networkfirewall_firewall_policy.plain.arn
  vpc_id              = "vpc-0a"

  subnet_mapping {
    subnet_id = "subnet-0a"
  }

  subnet_mapping {
    subnet_id = "subnet-0b"
  }
}

resource "aws_networkfirewall_firewall" "tls" {
  name                = "tls"
  firewall_policy_arn = aws_networkfirewall_firewall_policy.inspecting.arn
  vpc_id              = "vpc-0a"

  subnet_mapping {
    subnet_id = "subnet-0a"
  }

  subnet_mapping {
    subnet_id = "subnet-0b"
  }

  subnet_mapping {
    subnet_id = "subnet-0c"
  }
}

resource "aws_networkfirewall_firewall" "central" {
  name                = "central"
  firewall_policy_arn = aws_networkfirewall_firewall_policy.plain.arn
  transit_gateway_id  = "tgw-0a"

  availability_zone_mapping {
    availability_zone_id = "euc1-az1"
  }

  availability_zone_mapping {
    availability_zone_id = "euc1-az2"
  }
}

resource "aws_networkfirewall_vpc_endpoint_association" "spoke" {
  firewall_arn = aws_networkfirewall_firewall.edge.arn
  vpc_id       = "vpc-0b"

  subnet_mapping {
    subnet_id = "subnet-0d"
  }
}

resource "aws_wafv2_rule_group" "ours" {
  name     = "ours"
  scope    = "REGIONAL"
  capacity = 50

  rule {
    name     = "slow"
    priority = 1

    action {
      block {}
    }

    statement {
      rate_based_statement {
        limit = 1000
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "slow"
      sampled_requests_enabled   = false
    }
  }

  rule {
    name     = "slower"
    priority = 2

    action {
      block {}
    }

    statement {
      rate_based_statement {
        limit = 1000
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "slower"
      sampled_requests_enabled   = false
    }
  }

  rule {
    name     = "slowest"
    priority = 3

    action {
      block {}
    }

    statement {
      rate_based_statement {
        limit = 1000
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "slowest"
      sampled_requests_enabled   = false
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "ours"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_rule_group" "spare" {
  name     = "spare"
  scope    = "REGIONAL"
  capacity = 50

  rule {
    name     = "slow"
    priority = 1

    action {
      block {}
    }

    statement {
      rate_based_statement {
        limit = 1000
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "slow"
      sampled_requests_enabled   = false
    }
  }

  rule {
    name     = "slower"
    priority = 2

    action {
      block {}
    }

    statement {
      rate_based_statement {
        limit = 1000
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "slower"
      sampled_requests_enabled   = false
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "spare"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_rule_group" "worldwide" {
  name     = "worldwide"
  scope    = "CLOUDFRONT"
  capacity = 50

  rule {
    name     = "slow"
    priority = 1

    action {
      block {}
    }

    statement {
      rate_based_statement {
        limit = 1000
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "slow"
      sampled_requests_enabled   = false
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "worldwide"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl" "app" {
  name  = "app"
  scope = "REGIONAL"

  default_action {
    allow {}
  }

  rule {
    name     = "AWSManagedRulesCommonRuleSet"
    priority = 1

    override_action {
      none {}
    }

    statement {
      managed_rule_group_statement {
        name        = "AWSManagedRulesCommonRuleSet"
        vendor_name = "AWS"
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "AWSManagedRulesCommonRuleSet"
      sampled_requests_enabled   = false
    }
  }

  rule {
    name     = "slow"
    priority = 2

    action {
      block {}
    }

    statement {
      rate_based_statement {
        limit = 1000
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "slow"
      sampled_requests_enabled   = false
    }
  }

  rule {
    name     = "ours"
    priority = 3

    override_action {
      none {}
    }

    statement {
      rule_group_reference_statement {
        arn = aws_wafv2_rule_group.ours.arn
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "ours"
      sampled_requests_enabled   = false
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "app"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl" "shop" {
  name  = "shop"
  scope = "REGIONAL"

  default_action {
    allow {}
  }

  rule {
    name     = "ours"
    priority = 1

    override_action {
      none {}
    }

    statement {
      rule_group_reference_statement {
        arn = aws_wafv2_rule_group.ours.arn
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "ours"
      sampled_requests_enabled   = false
    }
  }

  rule {
    name     = "AWSManagedRulesBotControlRuleSet"
    priority = 2

    override_action {
      none {}
    }

    statement {
      managed_rule_group_statement {
        name        = "AWSManagedRulesBotControlRuleSet"
        vendor_name = "AWS"

        managed_rule_group_configs {
          aws_managed_rules_bot_control_rule_set {
            inspection_level = "COMMON"
          }
        }
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "AWSManagedRulesBotControlRuleSet"
      sampled_requests_enabled   = false
    }
  }

  rule {
    name     = "AWSManagedRulesATPRuleSet"
    priority = 3

    override_action {
      none {}
    }

    statement {
      managed_rule_group_statement {
        name        = "AWSManagedRulesATPRuleSet"
        vendor_name = "AWS"

        managed_rule_group_configs {
          aws_managed_rules_atp_rule_set {
            login_path = "/login"
          }
        }
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "AWSManagedRulesATPRuleSet"
      sampled_requests_enabled   = false
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "shop"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl" "site" {
  name  = "site"
  scope = "CLOUDFRONT"

  default_action {
    allow {}
  }

  rule {
    name     = "AWSManagedRulesBotControlRuleSet"
    priority = 1

    override_action {
      none {}
    }

    statement {
      managed_rule_group_statement {
        name        = "AWSManagedRulesBotControlRuleSet"
        vendor_name = "AWS"

        managed_rule_group_configs {
          aws_managed_rules_bot_control_rule_set {
            inspection_level = "TARGETED"
          }
        }
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "AWSManagedRulesBotControlRuleSet"
      sampled_requests_enabled   = false
    }
  }

  rule {
    name     = "AWSManagedRulesAntiDDoSRuleSet"
    priority = 2

    override_action {
      none {}
    }

    statement {
      managed_rule_group_statement {
        name        = "AWSManagedRulesAntiDDoSRuleSet"
        vendor_name = "AWS"

        managed_rule_group_configs {
          aws_managed_rules_anti_ddos_rule_set {
            client_side_action_config {
              challenge {
                usage_of_action = "DISABLED"
              }
            }
          }
        }
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "AWSManagedRulesAntiDDoSRuleSet"
      sampled_requests_enabled   = false
    }
  }

  rule {
    name     = "worldwide"
    priority = 3

    override_action {
      none {}
    }

    statement {
      rule_group_reference_statement {
        arn = aws_wafv2_rule_group.worldwide.arn
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "worldwide"
      sampled_requests_enabled   = false
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "site"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl" "empty" {
  name  = "empty"
  scope = "REGIONAL"

  default_action {
    allow {}
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "empty"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl" "partner" {
  name  = "partner"
  scope = "REGIONAL"

  default_action {
    allow {}
  }

  association_config {
    request_body {
      api_gateway {
        default_size_inspection_limit = "KB_64"
      }
    }
  }

  rule {
    name     = "OWASPRules"
    priority = 1

    override_action {
      none {}
    }

    statement {
      managed_rule_group_statement {
        name        = "OWASPRules"
        vendor_name = "Example Security"
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "OWASPRules"
      sampled_requests_enabled   = false
    }
  }

  rule {
    name     = "AWSManagedRulesACFPRuleSet"
    priority = 2

    override_action {
      none {}
    }

    statement {
      managed_rule_group_statement {
        name        = "AWSManagedRulesACFPRuleSet"
        vendor_name = "AWS"

        managed_rule_group_configs {
          aws_managed_rules_acfp_rule_set {
            creation_path          = "/signup"
            registration_page_path = "/join"

            request_inspection {
              payload_type = "JSON"
            }
          }
        }
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "AWSManagedRulesACFPRuleSet"
      sampled_requests_enabled   = false
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "partner"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl_rule" "alone" {
  name        = "alone"
  priority    = 50
  web_acl_arn = aws_wafv2_web_acl.site.arn

  action {
    block {}
  }

  statement {
    rate_based_statement {
      limit              = 1000
      aggregate_key_type = "IP"
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "alone"
    sampled_requests_enabled   = false
  }
}

locals {
  paid = {
    AWSManagedRulesBotControlRuleSet = "AWS"
    AWSManagedRulesATPRuleSet        = "AWS"
    AWSManagedRulesACFPRuleSet       = "AWS"
    AWSManagedRulesAntiDDoSRuleSet   = "AWS"
    OWASPRules                       = "Example Security"
  }
}

resource "aws_wafv2_web_acl_rule" "paid" {
  for_each = local.paid

  name        = each.key
  priority    = 60 + index(keys(local.paid), each.key)
  web_acl_arn = aws_wafv2_web_acl.empty.arn

  override_action {
    none {}
  }

  statement {
    managed_rule_group_statement {
      name        = each.key
      vendor_name = each.value
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "paid"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl_rule" "group" {
  name        = "group"
  priority    = 80
  web_acl_arn = aws_wafv2_web_acl.empty.arn

  override_action {
    none {}
  }

  statement {
    rule_group_reference_statement {
      arn = aws_wafv2_rule_group.ours.arn
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "group"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl_rule_group_association" "paid" {
  for_each = local.paid

  rule_name   = each.key
  priority    = 90 + index(keys(local.paid), each.key)
  web_acl_arn = aws_wafv2_web_acl.empty.arn

  managed_rule_group {
    name        = each.key
    vendor_name = each.value
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "paid"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl_rule_group_association" "bots" {
  rule_name   = "bots"
  priority    = 90
  web_acl_arn = aws_wafv2_web_acl.empty.arn

  managed_rule_group {
    name        = "AWSManagedRulesBotControlRuleSet"
    vendor_name = "AWS"
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "bots"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl_rule_group_association" "ours" {
  rule_name   = "ours"
  priority    = 90
  web_acl_arn = aws_wafv2_web_acl.empty.arn

  rule_group_reference {
    arn = aws_wafv2_rule_group.ours.arn
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "ours"
    sampled_requests_enabled   = false
  }
}
