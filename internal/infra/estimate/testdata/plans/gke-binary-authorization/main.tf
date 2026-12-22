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

resource "terraform_data" "known_later" {}

resource "google_container_cluster" "on" {
  name                = "on"
  location            = "europe-west3"
  enable_autopilot    = true
  deletion_protection = false

  binary_authorization {
    evaluation_mode = "PROJECT_SINGLETON_POLICY_ENFORCE"
  }
}

resource "google_container_cluster" "off" {
  name                = "off"
  location            = "europe-west3"
  enable_autopilot    = true
  deletion_protection = false

  binary_authorization {
    evaluation_mode = "DISABLED"
  }
}

# Whether it is on is known after apply.
resource "google_container_cluster" "later" {
  name                = "later"
  location            = "europe-west3"
  enable_autopilot    = true
  deletion_protection = false

  binary_authorization {
    evaluation_mode = terraform_data.known_later.id == "" ? "DISABLED" : "PROJECT_SINGLETON_POLICY_ENFORCE"
  }
}

resource "google_binary_authorization_policy" "main" {
  default_admission_rule {
    evaluation_mode  = "ALWAYS_ALLOW"
    enforcement_mode = "ENFORCED_BLOCK_AND_AUDIT_LOG"
  }
}
