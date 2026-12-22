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

# What it does, and where it sends, is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

# A trigger whose topic is written out has none of its own.
resource "google_eventarc_trigger" "written" {
  name     = "written"
  location = "europe-west3"
  matching_criteria {
    attribute = "type"
    value     = "google.cloud.pubsub.topic.v1.messagePublished"
  }
  transport {
    pubsub {
      topic = "projects/costroid-example/topics/orders"
    }
  }
  destination {
    workflow = "projects/costroid-example/locations/europe-west3/workflows/nightly"
  }
}

# How many changes it makes to a message is known after apply.
resource "google_eventarc_pipeline" "later" {
  location    = "europe-west3"
  pipeline_id = "later"
  destinations {
    topic = "projects/costroid-example/topics/orders"
  }
  dynamic "mediations" {
    for_each = toset([google_compute_network.seed.id])
    content {
      transformation {
        transformation_template = "message.removeFields([\"data.credit_card\"])"
      }
    }
  }
}

# The text of its one change is known after apply.
resource "google_eventarc_pipeline" "text" {
  location    = "europe-west3"
  pipeline_id = "text"
  destinations {
    topic = "projects/costroid-example/topics/orders"
  }
  mediations {
    transformation {
      transformation_template = google_compute_network.seed.id
    }
  }
}

# The format it writes is known after apply.
resource "google_eventarc_pipeline" "format" {
  location    = "europe-west3"
  pipeline_id = "format"
  destinations {
    topic = "projects/costroid-example/topics/orders"
    dynamic "output_payload_format" {
      for_each = toset([google_compute_network.seed.id])
      content {
        json {}
      }
    }
  }
}
