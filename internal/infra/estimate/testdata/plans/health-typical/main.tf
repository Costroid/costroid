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

# HTTPS, a text to look for, a check every 10 seconds and its latency are
# four optional features.
resource "aws_route53_health_check" "shop" {
  fqdn              = "shop.example.com"
  port              = 443
  type              = "HTTPS_STR_MATCH"
  search_string     = "ok"
  resource_path     = "/health"
  request_interval  = 10
  failure_threshold = 3
  measure_latency   = true
}

# At a partner, which the usage file says.
resource "aws_route53_health_check" "partner" {
  fqdn             = "api.example.org"
  port             = 443
  type             = "HTTPS"
  request_interval = 30
}

resource "aws_route53_health_check" "partner_port" {
  ip_address = "203.0.113.10"
  port       = 25
  type       = "TCP"
}

# On an address of the plan, so on AWS.
resource "aws_eip" "mail" {
  domain = "vpc"
}

resource "aws_route53_health_check" "mail" {
  ip_address    = aws_eip.mail.public_ip
  port          = 80
  type          = "HTTP_STR_MATCH"
  search_string = "ready"
}

resource "aws_cloudfront_function" "rewrite" {
  name    = "rewrite"
  runtime = "cloudfront-js-1.0"
  code    = "function handler(event) { return event.request; }"
}

# AWS does not bill for the check of a load balancer.
resource "aws_lb" "web" {
  name               = "web"
  load_balancer_type = "network"
  subnets            = ["subnet-00000000000000001"]
}

resource "aws_route53_health_check" "web" {
  fqdn = aws_lb.web.dns_name
  port = 443
  type = "HTTPS"
}

# Of other checks, and of an alarm: neither has an endpoint.
resource "aws_route53_health_check" "all" {
  type                   = "CALCULATED"
  child_health_threshold = 1
  child_healthchecks     = [aws_route53_health_check.shop.id, aws_route53_health_check.mail.id]
}

resource "aws_route53_health_check" "alarm" {
  type                            = "CLOUDWATCH_METRIC"
  cloudwatch_alarm_name           = "queue-depth"
  cloudwatch_alarm_region         = "eu-central-1"
  insufficient_data_health_status = "Healthy"
}

resource "aws_route53_health_check" "control" {
  type                = "RECOVERY_CONTROL"
  routing_control_arn = "arn:aws:route53-recovery-control::000000000000:controlpanel/0000/routingcontrol/0000"
}

resource "aws_elb" "classic" {
  name    = "classic"
  subnets = ["subnet-00000000000000001"]

  listener {
    lb_port           = 80
    lb_protocol       = "tcp"
    instance_port     = 80
    instance_protocol = "tcp"
  }
}

resource "aws_route53_health_check" "classic" {
  fqdn = aws_elb.classic.dns_name
  port = 80
  type = "TCP"
}

# The plan says that these two run on AWS, whatever the usage file says.
resource "aws_instance" "build" {
  ami           = "ami-00000000000000001"
  instance_type = "m7i.large"
}

resource "aws_route53_health_check" "build" {
  fqdn = aws_instance.build.public_dns
  port = 22
  type = "TCP"
}

resource "aws_cloudfront_distribution" "site" {
  enabled = true

  origin {
    domain_name = "origin.example.com"
    origin_id   = "origin"

    custom_origin_config {
      http_port              = 80
      https_port             = 443
      origin_protocol_policy = "https-only"
      origin_ssl_protocols   = ["TLSv1.2"]
    }
  }

  default_cache_behavior {
    target_origin_id       = "origin"
    viewer_protocol_policy = "https-only"
    allowed_methods        = ["GET", "HEAD"]
    cached_methods         = ["GET", "HEAD"]
    cache_policy_id        = "00000000-0000-0000-0000-000000000000"
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }

  viewer_certificate {
    cloudfront_default_certificate = true
  }
}

resource "aws_route53_health_check" "site" {
  fqdn             = aws_cloudfront_distribution.site.domain_name
  port             = 443
  type             = "HTTPS"
  request_interval = 30
}
