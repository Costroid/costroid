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

# An API with two caches and its measures turned on.
resource "aws_appsync_graphql_api" "orders" {
  name = "orders"
  authentication_type = "API_KEY"

  enhanced_metrics_config {
    data_source_level_metrics_behavior = "FULL_REQUEST_DATA_SOURCE_METRICS"
    operation_level_metrics_config = "ENABLED"
    resolver_level_metrics_behavior = "FULL_REQUEST_RESOLVER_METRICS"
  }

  log_config {
    cloudwatch_logs_role_arn = "arn:aws:iam::123456789012:role/logs"
    field_log_level = "ERROR"
  }
}

resource "aws_appsync_graphql_api" "merged" {
  name = "merged"
  authentication_type = "API_KEY"
  api_type = "MERGED"
  merged_api_execution_role_arn = "arn:aws:iam::123456789012:role/merge"
}

resource "aws_appsync_api_key" "orders" {
  api_id = aws_appsync_graphql_api.orders.id
}

resource "aws_appsync_api_cache" "small" {
  api_id = aws_appsync_graphql_api.orders.id
  api_caching_behavior = "FULL_REQUEST_CACHING"
  ttl = 300
  type = "SMALL"
}

resource "aws_appsync_api_cache" "medium" {
  api_id = aws_appsync_graphql_api.orders.id
  api_caching_behavior = "FULL_REQUEST_CACHING"
  ttl = 300
  type = "MEDIUM"
}

resource "aws_appsync_api_cache" "large" {
  api_id = aws_appsync_graphql_api.orders.id
  api_caching_behavior = "FULL_REQUEST_CACHING"
  ttl = 300
  type = "LARGE"
}

resource "aws_appsync_api_cache" "xlarge" {
  api_id = aws_appsync_graphql_api.orders.id
  api_caching_behavior = "FULL_REQUEST_CACHING"
  ttl = 300
  type = "XLARGE"
}

resource "aws_appsync_api_cache" "large_2x" {
  api_id = aws_appsync_graphql_api.orders.id
  api_caching_behavior = "FULL_REQUEST_CACHING"
  ttl = 300
  type = "LARGE_2X"
}

resource "aws_appsync_api_cache" "large_4x" {
  api_id = aws_appsync_graphql_api.orders.id
  api_caching_behavior = "FULL_REQUEST_CACHING"
  ttl = 300
  type = "LARGE_4X"
}

resource "aws_appsync_api_cache" "large_8x" {
  api_id = aws_appsync_graphql_api.orders.id
  api_caching_behavior = "FULL_REQUEST_CACHING"
  ttl = 300
  type = "LARGE_8X"
}

resource "aws_appsync_api_cache" "large_12x" {
  api_id = aws_appsync_graphql_api.orders.id
  api_caching_behavior = "FULL_REQUEST_CACHING"
  ttl = 300
  type = "LARGE_12X"
}

# A type of the older kind, which has no price in the list.
resource "aws_appsync_api_cache" "older" {
  api_id = aws_appsync_graphql_api.orders.id
  api_caching_behavior = "FULL_REQUEST_CACHING"
  ttl = 300
  type = "T2_MEDIUM"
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

    log_config {
      cloudwatch_logs_role_arn = "arn:aws:iam::123456789012:role/logs"
      log_level = "ERROR"
    }
  }
}

resource "aws_appconfig_application" "shop" {
  name = "shop"
}

resource "aws_appconfig_environment" "production" {
  name = "production"
  application_id = aws_appconfig_application.shop.id
}

resource "aws_codeartifact_domain" "packages" {
  domain = "packages"
}

resource "aws_codeartifact_repository" "go" {
  domain = aws_codeartifact_domain.packages.domain
  repository = "go"
}

resource "aws_codecommit_repository" "shop" {
  repository_name = "shop"
}

# A static site: no server renders its pages.
resource "aws_amplify_app" "site" {
  name = "site"
}

resource "aws_amplify_branch" "site" {
  app_id = aws_amplify_app.site.id
  branch_name = "main"
}

# A server renders the pages, and a firewall stands before them.
resource "aws_amplify_app" "shop" {
  name = "shop"
  platform = "WEB_COMPUTE"

  job_config {
    build_compute_type = "LARGE_16GB"
  }
}

resource "aws_wafv2_web_acl_association" "shop" {
  resource_arn = aws_amplify_app.shop.arn
  web_acl_arn = "arn:aws:wafv2:us-east-1:123456789012:global/webacl/shop/1"
}

resource "aws_amplify_app" "large" {
  name = "large"
  platform = "WEB_DYNAMIC"

  job_config {
    build_compute_type = "XLARGE_72GB"
  }
}
