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

resource "aws_cognito_user_pool" "usual" {
  name = "usual"
}

resource "aws_cognito_user_pool" "lite" {
  name           = "lite"
  user_pool_tier = "LITE"

  user_pool_add_ons {
    advanced_security_mode = "AUDIT"
  }
}

resource "aws_cognito_user_pool" "plus" {
  name           = "plus"
  user_pool_tier = "PLUS"
}

resource "aws_cognito_user_pool" "company" {
  name = "company"
}

resource "aws_cognito_user_pool_client" "web" {
  name         = "web"
  user_pool_id = aws_cognito_user_pool.usual.id
}

resource "aws_cognito_identity_pool" "web" {
  identity_pool_name = "web"
}

resource "aws_acmpca_certificate_authority" "main" {
  type = "ROOT"

  certificate_authority_configuration {
    key_algorithm     = "RSA_4096"
    signing_algorithm = "SHA512WITHRSA"

    subject {
      common_name = "main.example.com"
    }
  }
}

resource "aws_acmpca_certificate_authority" "brief" {
  type = "ROOT"
  usage_mode = "SHORT_LIVED_CERTIFICATE"

  certificate_authority_configuration {
    key_algorithm     = "RSA_4096"
    signing_algorithm = "SHA512WITHRSA"

    subject {
      common_name = "brief.example.com"
    }
  }
}

resource "aws_acmpca_certificate_authority" "asked" {
  type = "ROOT"
  revocation_configuration {
    ocsp_configuration {
      enabled = true
    }
  }

  certificate_authority_configuration {
    key_algorithm     = "RSA_4096"
    signing_algorithm = "SHA512WITHRSA"

    subject {
      common_name = "asked.example.com"
    }
  }
}
