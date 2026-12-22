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

# Keeps its messages for a day, and a function changes each.
resource "google_pubsub_topic" "events" {
  name                       = "events"
  message_retention_duration = "86400s"
  message_transforms {
    javascript_udf {
      function_name = "trim"
      code          = "function trim(message, metadata) { return message; }"
    }
  }
}

# Takes its messages from a bucket. Its function is switched off.
resource "google_pubsub_topic" "files" {
  name = "files"
  ingestion_data_source_settings {
    cloud_storage {
      bucket = "costroid-example-files"
      text_format {}
    }
  }
  message_transforms {
    disabled = true
    javascript_udf {
      function_name = "trim"
      code          = "function trim(message, metadata) { return message; }"
    }
  }
}

# Pulled, with the acknowledged messages kept and a backlog.
resource "google_pubsub_subscription" "worker" {
  name                  = "worker"
  topic                 = google_pubsub_topic.events.id
  retain_acked_messages = true
}

resource "google_pubsub_subscription" "warehouse" {
  name  = "warehouse"
  topic = google_pubsub_topic.events.id
  bigquery_config {
    table = "costroid-example.events.raw"
  }
}

resource "google_pubsub_subscription" "archive" {
  name  = "archive"
  topic = google_pubsub_topic.events.id
  cloud_storage_config {
    bucket = "costroid-example-archive"
  }
  # Switched off, so it changes nothing and costs nothing.
  message_transforms {
    disabled = true
    javascript_udf {
      function_name = "trim"
      code          = "function trim(message, metadata) { return message; }"
    }
  }
}
