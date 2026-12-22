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

# What a value comes to is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_logging_project_bucket_config" "later" {
  project        = "costroid-example"
  location       = "global"
  bucket_id      = "later"
  retention_days = length(google_compute_network.seed.id) > 0 ? 90 : 30
}

# Kept for longer, and no use stated.
resource "google_logging_project_bucket_config" "quiet" {
  project        = "costroid-example"
  location       = "global"
  bucket_id      = "quiet"
  retention_days = 90
}

# 0 stands for 30 days.
resource "google_logging_project_bucket_config" "zero" {
  project        = "costroid-example"
  location       = "global"
  bucket_id      = "zero"
  retention_days = 0
}

resource "google_logging_metric" "later" {
  name   = "later"
  filter = "severity>=ERROR"
  metric_descriptor {
    metric_kind = "DELTA"
    value_type  = length(google_compute_network.seed.id) > 0 ? "DISTRIBUTION" : "INT64"
  }
}

resource "google_monitoring_metric_descriptor" "later" {
  type         = "custom.googleapis.com/shop/later"
  display_name = "Later"
  description  = "Known after apply."
  metric_kind  = "GAUGE"
  value_type   = length(google_compute_network.seed.id) > 0 ? "DISTRIBUTION" : "INT64"
}

# Three places of the United States, which leave the free million behind with
# the sixth check. The eighth adds a place in Europe.
resource "google_monitoring_uptime_check_config" "us1" {
  display_name = "us1"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "us1.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period           = "60s"
  selected_regions = ["USA"]
}

resource "google_monitoring_uptime_check_config" "us2" {
  display_name = "us2"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "us2.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period           = "60s"
  selected_regions = ["USA"]
}

resource "google_monitoring_uptime_check_config" "us3" {
  display_name = "us3"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "us3.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period           = "60s"
  selected_regions = ["USA"]
}

resource "google_monitoring_uptime_check_config" "us4" {
  display_name = "us4"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "us4.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period           = "60s"
  selected_regions = ["USA"]
}

resource "google_monitoring_uptime_check_config" "us5" {
  display_name = "us5"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "us5.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period           = "60s"
  selected_regions = ["USA"]
}

resource "google_monitoring_uptime_check_config" "us6" {
  display_name = "us6"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "us6.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period           = "60s"
  selected_regions = ["USA"]
}

resource "google_monitoring_uptime_check_config" "us7" {
  display_name = "us7"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "us7.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period           = "60s"
  selected_regions = ["USA"]
}

resource "google_monitoring_uptime_check_config" "us8" {
  display_name = "us8"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "us8.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period           = "60s"
  selected_regions = ["USA", "EUROPE"]
}

# Another project has a free million of its own.
resource "google_monitoring_uptime_check_config" "elsewhere" {
  display_name = "elsewhere"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "elsewhere.costroid.example" }
  }
  http_check {
    path = "/"
  }
  project          = "costroid-other"
  period           = "60s"
  selected_regions = ["USA_OREGON", "EUROPE", "ASIA_PACIFIC", "SOUTH_AMERICA"]
}

# How often it runs, and from where, is known after apply.
resource "google_monitoring_uptime_check_config" "period" {
  display_name = "period"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "period.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period = length(google_compute_network.seed.id) > 0 ? "60s" : "300s"
}

resource "google_monitoring_uptime_check_config" "places" {
  display_name = "places"
  timeout      = "10s"
  monitored_resource {
    type   = "uptime_url"
    labels = { host = "places.costroid.example" }
  }
  http_check {
    path = "/"
  }
  period           = "60s"
  selected_regions = length(google_compute_network.seed.id) > 0 ? ["USA"] : ["USA", "EUROPE"]
}

# Synthetic monitors have a price of their own, however often they run.
resource "google_monitoring_uptime_check_config" "often" {
  count        = 5
  display_name = "often"
  timeout      = "30s"
  period       = "60s"
  synthetic_monitor {
    cloud_function_v2 {
      name = "projects/costroid-example/locations/europe-west3/functions/buy"
    }
  }
}

# The usage file says how often it runs.
resource "google_monitoring_uptime_check_config" "stated" {
  display_name = "stated"
  timeout      = "30s"
  period       = length(google_compute_network.seed.id) > 0 ? "60s" : "300s"
  synthetic_monitor {
    cloud_function_v2 {
      name = "projects/costroid-example/locations/europe-west3/functions/buy"
    }
  }
}

# No usage says so here.
resource "google_monitoring_uptime_check_config" "untold" {
  display_name = "untold"
  timeout      = "30s"
  period       = length(google_compute_network.seed.id) > 0 ? "60s" : "300s"
  synthetic_monitor {
    cloud_function_v2 {
      name = "projects/costroid-example/locations/europe-west3/functions/buy"
    }
  }
}
