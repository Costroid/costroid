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

resource "google_spanner_instance" "orders" {
  config       = "regional-europe-west3"
  display_name = "Orders"
  edition      = "ENTERPRISE"
  num_nodes    = 2
}

resource "google_spanner_database" "orders" {
  instance = google_spanner_instance.orders.name
  name     = "orders"
}

resource "google_spanner_backup_schedule" "orders" {
  instance           = google_spanner_instance.orders.name
  database           = google_spanner_database.orders.name
  name               = "nightly"
  retention_duration = "604800s"

  spec {
    cron_spec {
      text = "0 2 * * *"
    }
  }
  full_backup_spec {}
}

# The path of a configuration names its project first.
resource "google_spanner_instance" "ledger" {
  config           = "projects/costroid-example/instanceConfigs/regional-europe-west3"
  display_name     = "Ledger"
  edition          = "ENTERPRISE_PLUS"
  processing_units = 300
}

# The plan states no edition.
resource "google_spanner_instance" "plain" {
  config       = "regional-me-west1"
  display_name = "Plain"
  num_nodes    = 1
}

resource "google_spanner_instance" "scaled" {
  config       = "regional-europe-west3"
  display_name = "Scaled"
  edition      = "ENTERPRISE"

  autoscaling_config {
    autoscaling_limits {
      min_processing_units = 1000
      max_processing_units = 5000
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

# The usage file states what it runs on average.
resource "google_spanner_instance" "measured" {
  config       = "regional-europe-west3"
  display_name = "Measured"
  edition      = "ENTERPRISE"

  autoscaling_config {
    autoscaling_limits {
      min_processing_units = 1000
      max_processing_units = 9000
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

resource "google_spanner_instance" "nodes" {
  config       = "regional-europe-west3"
  display_name = "Nodes"
  edition      = "ENTERPRISE_PLUS"

  autoscaling_config {
    autoscaling_limits {
      min_nodes = 3
      max_nodes = 8
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

resource "google_spanner_instance" "trial" {
  config        = "regional-europe-west3"
  display_name  = "Trial"
  instance_type = "FREE_INSTANCE"
}

resource "google_spanner_instance" "wide" {
  config       = "eur3"
  display_name = "Wide"
  edition      = "ENTERPRISE_PLUS"
  num_nodes    = 1
}

resource "google_spanner_instance" "unnamed" {
  config       = "regional-europe-west3"
  display_name = "Unnamed"
  edition      = "EDITION_UNSPECIFIED"
  num_nodes    = 1
}


# Standard does not scale by itself, so with no edition stated Enterprise is
# the least this one can be.
resource "google_spanner_instance" "grows" {
  config       = "regional-europe-west3"
  display_name = "Grows"

  autoscaling_config {
    autoscaling_limits {
      min_nodes = 1
      max_nodes = 3
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}
