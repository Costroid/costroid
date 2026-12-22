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

resource "aws_route53_resolver_firewall_domain_list" "blocked" {
  name = "blocked"
  domains = ["example.com.", "*.example.net.", "example.org."]
}

# Its names come from a file, so the usage file counts them.
resource "aws_route53_resolver_firewall_domain_list" "imported" {
  name = "imported"
}

resource "aws_route53_resolver_firewall_domain_list" "empty" {
  name = "empty"
}

resource "aws_route53_resolver_firewall_rule_group" "plain" {
  name = "plain"
}

resource "aws_route53_resolver_firewall_rule" "plain" {
  name = "plain"
  action = "ALERT"
  priority = 100
  firewall_rule_group_id = aws_route53_resolver_firewall_rule_group.plain.id
  firewall_domain_list_id = aws_route53_resolver_firewall_domain_list.blocked.id
}

resource "aws_route53_resolver_firewall_rule_group" "advanced" {
  name = "advanced"
}

resource "aws_route53_resolver_firewall_rule" "tunnels" {
  name = "tunnels"
  action = "ALERT"
  priority = 100
  firewall_rule_group_id = aws_route53_resolver_firewall_rule_group.advanced.id
  dns_threat_protection = "DNS_TUNNELING"
  confidence_threshold = "HIGH"
}

resource "aws_route53_resolver_firewall_rule" "generated" {
  name = "generated"
  action = "ALERT"
  priority = 100
  firewall_rule_group_id = aws_route53_resolver_firewall_rule_group.advanced.id
  dns_threat_protection = "DGA"
  confidence_threshold = "LOW"
}

resource "aws_route53_resolver_firewall_rule_group_association" "plain" {
  name = "plain"
  priority = 101
  vpc_id = "vpc-0123456789abcdef0"
  firewall_rule_group_id = aws_route53_resolver_firewall_rule_group.plain.id
}

# Two advanced rules in one group are billed once.
resource "aws_route53_resolver_firewall_rule_group_association" "advanced" {
  name = "advanced"
  priority = 101
  vpc_id = "vpc-0123456789abcdef0"
  firewall_rule_group_id = aws_route53_resolver_firewall_rule_group.advanced.id
}

resource "aws_route53_resolver_firewall_rule_group_association" "busy" {
  name = "busy"
  priority = 101
  vpc_id = "vpc-0123456789abcdef0"
  firewall_rule_group_id = aws_route53_resolver_firewall_rule_group.plain.id
}

resource "aws_route53_resolver_firewall_rule_group_association" "elsewhere" {
  name = "elsewhere"
  priority = 101
  vpc_id = "vpc-0123456789abcdef0"
  firewall_rule_group_id = "rslvr-frg-0123456789abcdef"
}
