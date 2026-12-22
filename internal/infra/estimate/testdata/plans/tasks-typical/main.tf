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

resource "google_cloud_tasks_queue" "mail" {
  name     = "mail"
  location = "europe-west3"
  rate_limits {
    max_dispatches_per_second = 50
  }
}

resource "google_cloud_tasks_queue_iam_member" "mail" {
  name   = google_cloud_tasks_queue.mail.id
  role   = "roles/cloudtasks.enqueuer"
  member = "serviceAccount:shop@costroid-example.iam.gserviceaccount.com"
}

resource "google_workflows_workflow" "nightly" {
  name            = "nightly"
  region          = "europe-west3"
  source_contents = "main:\n  steps:\n    - done:\n        return: true\n"
}

resource "google_pubsub_topic" "orders" {
  name = "orders"
}

# Reads a topic of the plan, whose messages are priced with the topic.
resource "google_eventarc_trigger" "orders" {
  name     = "orders"
  location = "europe-west3"
  matching_criteria {
    attribute = "type"
    value     = "google.cloud.pubsub.topic.v1.messagePublished"
  }
  transport {
    pubsub {
      topic = google_pubsub_topic.orders.id
    }
  }
  destination {
    workflow = google_workflows_workflow.nightly.id
  }
}

# Has a topic of its own.
resource "google_eventarc_trigger" "uploads" {
  name            = "uploads"
  location        = "europe-west3"
  service_account = "events@costroid-example.iam.gserviceaccount.com"
  matching_criteria {
    attribute = "type"
    value     = "google.cloud.storage.object.v1.finalized"
  }
  matching_criteria {
    attribute = "bucket"
    value     = "costroid-example-uploads"
  }
  destination {
    cloud_run_service {
      service = "resize"
      region  = "europe-west3"
    }
  }
}

# The events of another provider come over a channel, which has the topic.
resource "google_eventarc_channel" "partner" {
  name                 = "partner"
  location             = "europe-west3"
  third_party_provider = "projects/costroid-example/locations/europe-west3/providers/partner"
}

resource "google_eventarc_trigger" "partner" {
  name     = "partner"
  location = "europe-west3"
  channel  = google_eventarc_channel.partner.id
  matching_criteria {
    attribute = "type"
    value     = "partner.user.v1.created"
  }
  destination {
    workflow = google_workflows_workflow.nightly.id
  }
}

resource "google_eventarc_message_bus" "company" {
  location       = "europe-west3"
  message_bus_id = "company"
}

resource "google_eventarc_google_api_source" "audit" {
  location             = "europe-west3"
  google_api_source_id = "audit"
  destination          = google_eventarc_message_bus.company.id
}

# Hands each message on as it came.
resource "google_eventarc_pipeline" "plain" {
  location    = "europe-west3"
  pipeline_id = "plain"
  destinations {
    workflow = google_workflows_workflow.nightly.id
  }
}

resource "google_eventarc_enrollment" "plain" {
  location      = "europe-west3"
  enrollment_id = "plain"
  message_bus   = google_eventarc_message_bus.company.id
  destination   = google_eventarc_pipeline.plain.id
  cel_match     = "message.type == 'order.created'"
}

# Changes each message.
resource "google_eventarc_pipeline" "changed" {
  location    = "europe-west3"
  pipeline_id = "changed"
  destinations {
    topic = google_pubsub_topic.orders.id
  }
  mediations {
    transformation {
      transformation_template = "message.removeFields([\"data.credit_card\"])"
    }
  }
}

# Writes each message in another format.
resource "google_eventarc_pipeline" "converted" {
  location    = "europe-west3"
  pipeline_id = "converted"
  input_payload_format {
    json {}
  }
  destinations {
    topic = google_pubsub_topic.orders.id
    output_payload_format {
      avro {
        schema_definition = "{\"type\": \"record\", \"name\": \"order\", \"fields\": [{\"name\": \"id\", \"type\": \"string\"}]}"
      }
    }
  }
}
