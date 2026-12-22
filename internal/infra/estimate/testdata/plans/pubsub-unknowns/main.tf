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

# With no use stated, each part names its key.
resource "google_pubsub_topic" "stream" {
  name                       = "stream"
  message_retention_duration = "86400s"
  ingestion_data_source_settings {
    aws_kinesis {
      stream_arn          = "arn:aws:kinesis:eu-central-1:111111111111:stream/orders"
      consumer_arn        = "arn:aws:kinesis:eu-central-1:111111111111:stream/orders/consumer/app:1"
      aws_role_arn        = "arn:aws:iam::111111111111:role/pubsub"
      gcp_service_account = "ingest@costroid-example.iam.gserviceaccount.com"
    }
  }
}

# A transform that asks a model.
resource "google_pubsub_subscription" "enriched" {
  name  = "enriched"
  topic = google_pubsub_topic.stream.id
  message_transforms {
    ai_inference {
      endpoint = "projects/costroid-example/locations/europe-west3/endpoints/1"
      unstructured_inference {}
    }
  }
}

resource "google_pubsub_subscription" "table" {
  name  = "table"
  topic = google_pubsub_topic.stream.id
  bigtable_config {
    table = "projects/costroid-example/instances/events/tables/raw"
  }
  message_transforms {
    javascript_udf {
      function_name = "trim"
      code          = "function trim(message, metadata) { return message; }"
    }
  }
}

# How long it keeps its messages is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_pubsub_topic" "later" {
  name                       = "later"
  message_retention_duration = length(google_compute_network.seed.id) > 0 ? "86400s" : "172800s"
}
