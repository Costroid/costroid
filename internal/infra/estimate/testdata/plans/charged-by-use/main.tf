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

resource "google_storage_bucket" "data" {
  name     = "costroid-example-data"
  location = "EUROPE-WEST3"
}

resource "google_storage_anywhere_cache" "main" {
  bucket = google_storage_bucket.data.name
  zone   = "europe-west3-a"
}

resource "google_storage_anywhere_cache" "unstated" {
  bucket = google_storage_bucket.data.name
  zone   = "europe-west3-b"
}

resource "google_identity_platform_config" "main" {
  autodelete_anonymous_users = true
}

resource "google_recaptcha_enterprise_key" "main" {
  display_name = "main"
  web_settings {
    integration_type  = "SCORE"
    allow_all_domains = true
  }
}

resource "google_recaptcha_enterprise_key" "unstated" {
  display_name = "unstated"
  web_settings {
    integration_type  = "SCORE"
    allow_all_domains = true
  }
}

resource "google_network_management_connectivity_test" "main" {
  name = "main"
  source {
    ip_address = "10.0.0.2"
    network    = "projects/costroid-example/global/networks/main"
  }
  destination {
    ip_address = "10.0.0.3"
    network    = "projects/costroid-example/global/networks/main"
  }
}

resource "google_network_management_connectivity_test" "unstated" {
  name = "unstated"
  source {
    ip_address = "10.0.0.2"
    network    = "projects/costroid-example/global/networks/main"
  }
  destination {
    ip_address = "10.0.0.3"
    network    = "projects/costroid-example/global/networks/main"
  }
}

resource "google_endpoints_service" "main" {
  service_name   = "main.endpoints.costroid-example.cloud.goog"
  openapi_config = "swagger: '2.0'"
}

resource "google_endpoints_service" "unstated" {
  service_name   = "unstated.endpoints.costroid-example.cloud.goog"
  openapi_config = "swagger: '2.0'"
}

resource "google_sourcerepo_repository" "main" {
  name = "main"
}

resource "google_sourcerepo_repository" "unstated" {
  name = "unstated"
}

resource "google_parameter_manager_parameter" "sizes" {
  parameter_id = "sizes"

}

resource "google_parameter_manager_parameter_version" "sizes" {
  parameter            = google_parameter_manager_parameter.sizes.id
  parameter_version_id = "v1"
  parameter_data       = "size=2"
}

resource "google_parameter_manager_regional_parameter" "limits" {
  parameter_id = "limits"
  location     = "europe-west3"

}

resource "google_parameter_manager_regional_parameter_version" "limits" {
  parameter            = google_parameter_manager_regional_parameter.limits.id
  parameter_version_id = "v1"
  parameter_data       = "size=2"
}
