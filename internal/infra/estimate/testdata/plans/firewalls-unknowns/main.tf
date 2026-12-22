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

resource "terraform_data" "choice" {
  input = "later"
}

resource "aws_subnet" "edge" {
  vpc_id     = "vpc-0a"
  cidr_block = "10.0.1.0/24"
}

resource "aws_networkfirewall_firewall_policy" "perhaps" {
  name = "perhaps"

  firewall_policy {
    stateless_default_actions          = ["aws:forward_to_sfe"]
    stateless_fragment_default_actions = ["aws:forward_to_sfe"]
    tls_inspection_configuration_arn   = terraform_data.choice.output
  }
}

resource "aws_networkfirewall_firewall" "perhaps" {
  name                = "perhaps"
  firewall_policy_arn = aws_networkfirewall_firewall_policy.perhaps.arn
  vpc_id              = "vpc-0a"

  subnet_mapping {
    subnet_id = aws_subnet.edge.id
  }

  subnet_mapping {
    subnet_id = "subnet-0b"
  }
}

resource "aws_networkfirewall_firewall" "elsewhere" {
  name                = "elsewhere"
  firewall_policy_arn = "arn:aws:network-firewall:eu-central-1:111111111111:firewall-policy/shared"
  vpc_id              = "vpc-0a"

  subnet_mapping {
    subnet_id = "subnet-0a"
  }
}

resource "aws_wafv2_rule_group" "unused" {
  name     = "unused"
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

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "unused"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_rule_group" "text" {
  name       = "text"
  scope      = "REGIONAL"
  capacity   = 10
  rules_json = jsonencode([])

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "text"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl" "text" {
  name  = "text"
  scope = "REGIONAL"

  default_action {
    allow {}
  }
  rule_json = jsonencode([])

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "text"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl" "bots" {
  name  = "bots"
  scope = "REGIONAL"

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
    priority = 2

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

  rule {
    name     = "AWSManagedRulesAntiDDoSRuleSet"
    priority = 3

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

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "bots"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl_rule_group_association" "far" {
  rule_name   = "far"
  priority    = 60
  web_acl_arn = "arn:aws:wafv2:us-east-1:111111111111:global/webacl/shared/0a"

  managed_rule_group {
    name        = "AWSManagedRulesCommonRuleSet"
    vendor_name = "AWS"
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "far"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl_rule" "away" {
  name        = "away"
  priority    = 50
  web_acl_arn = "arn:aws:wafv2:eu-central-1:111111111111:regional/webacl/shared/0a"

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
    metric_name                = "away"
    sampled_requests_enabled   = false
  }
}
