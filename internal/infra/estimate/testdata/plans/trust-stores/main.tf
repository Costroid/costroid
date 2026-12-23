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

locals {
  certificate = "arn:aws:acm:eu-central-1:111122223333:certificate/11111111-2222-3333-4444-555555555555"
  application = "arn:aws:elasticloadbalancing:eu-central-1:111122223333:loadbalancer/app/web/0a1b2c3d4e5f6071"
  network     = "arn:aws:elasticloadbalancing:eu-central-1:111122223333:loadbalancer/net/api/0a1b2c3d4e5f6071"
  group       = "arn:aws:elasticloadbalancing:eu-central-1:111122223333:targetgroup/web/0a1b2c3d4e5f6071"
}

resource "aws_lb_trust_store" "web" {
  name                             = "web"
  ca_certificates_bundle_s3_bucket = "certificates"
  ca_certificates_bundle_s3_key    = "web.pem"
}

resource "aws_lb_trust_store_revocation" "web" {
  trust_store_arn       = aws_lb_trust_store.web.arn
  revocations_s3_bucket = "certificates"
  revocations_s3_key    = "web.crl"
}

resource "aws_lb_listener" "web" {
  load_balancer_arn = local.application
  port              = 443
  protocol          = "HTTPS"
  certificate_arn   = local.certificate

  default_action {
    type             = "forward"
    target_group_arn = local.group
  }

  mutual_authentication {
    mode            = "verify"
    trust_store_arn = aws_lb_trust_store.web.arn
  }
}

# On a Network Load Balancer.
resource "aws_lb_trust_store" "api" {
  name                             = "api"
  ca_certificates_bundle_s3_bucket = "certificates"
  ca_certificates_bundle_s3_key    = "api.pem"
}

resource "aws_lb_listener" "api" {
  load_balancer_arn = local.network
  port              = 443
  protocol          = "TLS"
  certificate_arn   = local.certificate

  default_action {
    type             = "forward"
    target_group_arn = local.group
  }

  mutual_authentication {
    mode            = "verify"
    trust_store_arn = aws_lb_trust_store.api.arn
  }
}

# Two listeners, which may be of one load balancer.
resource "aws_lb_trust_store" "shared" {
  name                             = "shared"
  ca_certificates_bundle_s3_bucket = "certificates"
  ca_certificates_bundle_s3_key    = "shared.pem"
}

resource "aws_lb_listener" "shared" {
  count = 2

  load_balancer_arn = local.application
  port              = 8443 + count.index
  protocol          = "HTTPS"
  certificate_arn   = local.certificate

  default_action {
    type             = "forward"
    target_group_arn = local.group
  }

  mutual_authentication {
    mode            = "verify"
    trust_store_arn = aws_lb_trust_store.shared.arn
  }
}

# No listener of the plan names it, so its hours wait for the usage file.
resource "aws_lb_trust_store" "spare" {
  name                             = "spare"
  ca_certificates_bundle_s3_bucket = "certificates"
  ca_certificates_bundle_s3_key    = "spare.pem"
}

resource "aws_cloudfront_trust_store" "site" {
  name = "site"

  ca_certificates_bundle_source {
    ca_certificates_bundle_s3_location {
      bucket = "certificates"
      key    = "site.pem"
      region = "eu-central-1"
    }
  }
}

# What a policy scans is in the usage file.
resource "aws_sns_topic" "orders" {
  name = "orders"
}

resource "aws_sns_topic_data_protection_policy" "orders" {
  arn = aws_sns_topic.orders.arn
  policy = jsonencode({
    Name      = "orders"
    Version   = "2021-06-01"
    Statement = [{ Sid = "audit", DataDirection = "Inbound", Operation = { Audit = { SampleRate = "99" } } }]
  })
}

# Free, or a part of what is charged beside them.
resource "aws_kms_ciphertext" "word" {
  key_id    = "alias/orders"
  plaintext = "invented"
}

resource "aws_dynamodb_resource_policy" "orders" {
  resource_arn = "arn:aws:dynamodb:eu-central-1:111122223333:table/orders"
  policy       = jsonencode({ Version = "2012-10-17", Statement = [] })
}
