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

resource "google_bigtable_instance" "events" {
  name = "events"

  cluster {
    cluster_id   = "events-frankfurt"
    zone         = "europe-west3-a"
    num_nodes    = 3
    storage_type = "SSD"
  }

  cluster {
    cluster_id = "events-tel-aviv"
    zone       = "me-west1-b"
    num_nodes  = 2
  }
}

resource "google_bigtable_table" "events" {
  name          = "events"
  instance_name = google_bigtable_instance.events.name

  column_family {
    family = "raw"
  }
}

resource "google_bigtable_gc_policy" "events" {
  instance_name   = google_bigtable_instance.events.name
  table           = google_bigtable_table.events.name
  column_family   = "raw"
  deletion_policy = "ABANDON"

  max_age {
    duration = "168h"
  }
}

resource "google_bigtable_app_profile" "events" {
  instance                     = google_bigtable_instance.events.name
  app_profile_id               = "events"
  multi_cluster_routing_use_any = true
}

resource "google_bigtable_instance" "archive" {
  name    = "archive"
  edition = "ENTERPRISE_PLUS"

  cluster {
    cluster_id   = "archive-a"
    zone         = "europe-west3-b"
    storage_type = "HDD"

    autoscaling_config {
      min_nodes  = 2
      max_nodes  = 6
      cpu_target = 50
    }
  }
}

# The usage file states what it runs on average.
resource "google_bigtable_instance" "measured" {
  name    = "measured"
  edition = "ENTERPRISE"

  cluster {
    cluster_id = "measured-a"
    zone       = "europe-west3-c"

    autoscaling_config {
      min_nodes  = 1
      max_nodes  = 9
      cpu_target = 60
    }
  }
}

# The plan states no nodes.
resource "google_bigtable_instance" "open" {
  name = "open-instance"

  cluster {
    cluster_id = "open-a"
    zone       = "europe-west3-a"
  }
}
