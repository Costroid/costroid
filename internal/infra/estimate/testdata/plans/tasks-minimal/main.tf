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
}

resource "google_workflows_workflow" "nightly" {
  name            = "nightly"
  source_contents = "main:\n  steps:\n    - done:\n        return: true\n"
}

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

resource "google_eventarc_channel" "partner" {
  name     = "partner"
  location = "europe-west3"
}

resource "google_eventarc_message_bus" "company" {
  location       = "europe-west3"
  message_bus_id = "company"
}
