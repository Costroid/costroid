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

# Its output is known only after the apply.
resource "terraform_data" "later" {
  input = "later"
}

resource "google_dialogflow_cx_agent" "support" {
  display_name          = "support"
  location              = "europe-west3"
  default_language_code = "en"
  time_zone             = "Europe/Berlin"
}

resource "google_dialogflow_cx_agent" "unstated" {
  display_name          = "unstated"
  location              = "europe-west3"
  default_language_code = "en"
  time_zone             = "Europe/Berlin"
}

resource "google_dialogflow_cx_flow" "orders" {
  parent       = google_dialogflow_cx_agent.support.id
  display_name = "orders"
}

resource "google_document_ai_processor" "scans" {
  display_name = "scans"
  location     = "eu"
  type         = "OCR_PROCESSOR"
}

resource "google_document_ai_processor" "invoices" {
  display_name = "invoices"
  location     = "eu"
  type         = "INVOICE_PROCESSOR"
}

resource "google_document_ai_processor" "forms" {
  display_name = "forms"
  location     = "eu"
  type         = "FORM_PARSER_PROCESSOR"
}

resource "google_document_ai_processor" "idle" {
  display_name = "idle"
  location     = "eu"
  type         = "OCR_PROCESSOR"
}

resource "google_document_ai_processor" "later" {
  display_name = "later"
  location     = "eu"
  type         = terraform_data.later.output
}

resource "google_discovery_engine_data_store" "docs" {
  location          = "eu"
  data_store_id     = "docs"
  display_name      = "docs"
  industry_vertical = "GENERIC"
  content_config    = "NO_CONTENT"
  solution_types    = ["SOLUTION_TYPE_SEARCH"]
}

resource "google_discovery_engine_data_store" "unstated" {
  location          = "eu"
  data_store_id     = "unstated"
  display_name      = "unstated"
  industry_vertical = "GENERIC"
  content_config    = "NO_CONTENT"
  solution_types    = ["SOLUTION_TYPE_SEARCH"]
}

resource "google_discovery_engine_search_engine" "plain" {
  engine_id      = "plain"
  collection_id  = "default_collection"
  location       = "eu"
  display_name   = "plain"
  data_store_ids = ["docs"]
  search_engine_config {
  }
}

resource "google_discovery_engine_search_engine" "site" {
  engine_id      = "site"
  collection_id  = "default_collection"
  location       = "eu"
  display_name   = "site"
  data_store_ids = ["docs"]
  search_engine_config {
    search_tier = "SEARCH_TIER_ENTERPRISE"
  }
}

resource "google_discovery_engine_search_engine" "films" {
  engine_id         = "films"
  collection_id     = "default_collection"
  location          = "eu"
  display_name      = "films"
  data_store_ids    = ["docs"]
  industry_vertical = "MEDIA"
  search_engine_config {
  }
}

resource "google_discovery_engine_search_engine" "intranet" {
  engine_id      = "intranet"
  collection_id  = "default_collection"
  location       = "eu"
  display_name   = "intranet"
  data_store_ids = ["docs"]
  app_type       = "APP_TYPE_INTRANET"
  search_engine_config {
  }
}

resource "google_parallelstore_instance" "scratch" {
  instance_id  = "scratch"
  location     = "europe-west3-b"
  capacity_gib = 12000

}

resource "google_parallelstore_instance" "kept" {
  instance_id     = "kept"
  location        = "europe-west3"
  capacity_gib    = 12000
  deployment_type = "PERSISTENT"
}
