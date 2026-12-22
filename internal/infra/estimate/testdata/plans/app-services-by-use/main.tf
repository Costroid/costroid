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

resource "aws_appsync_graphql_api" "orders" {
  name = "orders"
  authentication_type = "API_KEY"
}

resource "aws_appsync_api" "events" {
  name = "events"

  event_config {
    auth_provider {
      auth_type = "API_KEY"
    }
    connection_auth_mode {
      auth_type = "API_KEY"
    }
    default_publish_auth_mode {
      auth_type = "API_KEY"
    }
    default_subscribe_auth_mode {
      auth_type = "API_KEY"
    }
  }
}

resource "aws_appconfig_environment" "production" {
  name = "production"
  application_id = "abc1234"
}

resource "aws_codeartifact_domain" "packages" {
  domain = "packages"
}

resource "aws_codecommit_repository" "shop" {
  repository_name = "shop"
}

resource "aws_amplify_app" "site" {
  name = "site"
}

resource "aws_amplify_app" "shop" {
  name = "shop"
  platform = "WEB_COMPUTE"
}
