terraform {
  required_providers {
    google = { source = "hashicorp/google", version = "8.12.0" }
  }
}

# No Google account: an invented token, which a plan with -refresh=false
# never sends.
provider "google" {
  project      = "costroid-example"
  region       = "europe-west3"
  access_token = "invented-token"
}

# Keeps its logs for 30 days, which costs nothing more.
resource "google_logging_project_bucket_config" "app" {
  project        = "costroid-example"
  location       = "europe-west3"
  bucket_id      = "app"
  retention_days = 30
}

resource "google_logging_project_bucket_config" "year" {
  project        = "costroid-example"
  location       = "global"
  bucket_id      = "_Default"
  retention_days = 365
}

# A day more than what is included.
resource "google_logging_folder_bucket_config" "security" {
  folder         = "folders/100000000001"
  location       = "global"
  bucket_id      = "security"
  retention_days = 31
}

resource "google_logging_organization_bucket_config" "audit" {
  organization   = "100000000002"
  location       = "global"
  bucket_id      = "audit"
  retention_days = 400
}

resource "google_logging_billing_account_bucket_config" "billing" {
  billing_account = "000000-000000-000000"
  location        = "global"
  bucket_id       = "billing"
  retention_days  = 7
}

# Holds the audit logs, which are free.
resource "google_logging_project_bucket_config" "required" {
  project        = "costroid-example"
  location       = "global"
  bucket_id      = "_Required"
  retention_days = 400
}

resource "google_logging_project_sink" "security" {
  name        = "security"
  destination = "logging.googleapis.com/${google_logging_folder_bucket_config.security.id}"
}

# Counts the lines that match, 8 bytes a point.
resource "google_logging_metric" "errors" {
  name   = "errors"
  filter = "severity>=ERROR"
}

# A distribution is 80 bytes a point.
resource "google_logging_metric" "latency" {
  name            = "latency"
  filter          = "resource.type=http_load_balancer"
  value_extractor = "EXTRACT(jsonPayload.latency)"
  metric_descriptor {
    metric_kind = "DELTA"
    value_type  = "DISTRIBUTION"
  }
}

resource "google_monitoring_metric_descriptor" "carts" {
  type         = "custom.googleapis.com/shop/carts"
  display_name = "Open carts"
  description  = "The carts that are open."
  metric_kind  = "GAUGE"
  value_type   = "INT64"
}

resource "google_monitoring_metric_descriptor" "sizes" {
  type         = "custom.googleapis.com/shop/sizes"
  display_name = "Cart sizes"
  description  = "The size of the carts."
  metric_kind  = "GAUGE"
  value_type   = "DISTRIBUTION"
}

# Four checks of 267,840 runs a month each: the first three and most of the
# fourth are in the free million.
resource "google_monitoring_uptime_check_config" "api" {
  display_name = "api"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "api.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period = "60s"
}

resource "google_monitoring_uptime_check_config" "login" {
  display_name = "login"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "login.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period = "60s"
}

resource "google_monitoring_uptime_check_config" "search" {
  display_name = "search"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "search.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period = "60s"
}

resource "google_monitoring_uptime_check_config" "shop" {
  display_name = "shop"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "shop.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period = "60s"
}

# The function it calls is charged on its own.
resource "google_monitoring_uptime_check_config" "synthetic" {
  display_name = "synthetic"
  timeout      = "30s"
  period       = "600s"
  synthetic_monitor {
    cloud_function_v2 {
      name = "projects/costroid-example/locations/europe-west3/functions/buy"
    }
  }
}

resource "google_monitoring_uptime_check_config" "counted" {
  display_name = "counted"
  timeout      = "30s"
  period       = "900s"
  synthetic_monitor {
    cloud_function_v2 {
      name = "projects/costroid-example/locations/europe-west3/functions/pay"
    }
  }
}
