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

resource "aws_route53_resolver_firewall_domain_list" "names" {
  name = "names"
  domains = terraform_data.late.output == "x" ? ["example.com."] : ["example.net.", "example.org."]
}

resource "aws_route53_resolver_firewall_rule_group" "kind" {
  name = "kind"
}

resource "aws_route53_resolver_firewall_rule" "kind" {
  name = "kind"
  action = "ALERT"
  priority = 100
  firewall_rule_group_id = aws_route53_resolver_firewall_rule_group.kind.id
  dns_threat_protection = terraform_data.late.output == "x" ? "DGA" : "DNS_TUNNELING"
  confidence_threshold = "HIGH"
}

resource "aws_route53_resolver_firewall_rule_group_association" "kind" {
  name = "kind"
  priority = 101
  vpc_id = "vpc-0123456789abcdef0"
  firewall_rule_group_id = aws_route53_resolver_firewall_rule_group.kind.id
}

resource "aws_route53_resolver_firewall_rule_group_association" "group" {
  name = "group"
  priority = 101
  vpc_id = "vpc-0123456789abcdef0"
  firewall_rule_group_id = terraform_data.late.output == "x" ? "rslvr-frg-0123456789abcdef" : "rslvr-frg-abcdef0123456789"
}
