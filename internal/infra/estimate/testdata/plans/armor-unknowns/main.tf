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
  zone         = "europe-west3-a"
  access_token = "invented-token"
}

resource "terraform_data" "settings" {
  input = "made with the plan"
}

resource "google_compute_security_policy" "rules_untold" {
  name = "rules-untold"
  dynamic "rule" {
    for_each = toset(terraform_data.settings.id == "" ? ["1000"] : ["1000", "2000"])
    content {
      action   = "deny(403)"
      priority = rule.value
      match {
        versioned_expr = "SRC_IPS_V1"
        config {
          src_ip_ranges = ["198.51.100.0/24"]
        }
      }
    }
  }
}

resource "google_compute_region_security_policy" "rules_untold" {
  name = "rules-untold"
  dynamic "rules" {
    for_each = toset(terraform_data.settings.id == "" ? ["1000"] : ["1000", "2000"])
    content {
      action   = "deny(403)"
      priority = rules.value
      match {
        versioned_expr = "SRC_IPS_V1"
        config {
          src_ip_ranges = ["198.51.100.0/24"]
        }
      }
    }
  }
}

resource "google_compute_security_policy" "priority_untold" {
  name = "priority-untold"
  rule {
    action   = "deny(403)"
    priority = length(terraform_data.settings.id)
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["198.51.100.0/24"]
      }
    }
  }
}

resource "google_compute_security_policy_rule" "priority_untold" {
  security_policy = google_compute_security_policy.priority_untold.name
  action          = "deny(403)"
  priority        = length(terraform_data.settings.id)
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["203.0.113.0/24"]
    }
  }
}

resource "google_compute_region_security_policy" "kind_untold" {
  name = "kind-untold"
  type = terraform_data.settings.id
}

resource "google_compute_region_security_policy_rule" "kind_untold" {
  region          = "europe-west3"
  security_policy = google_compute_region_security_policy.kind_untold.name
  action          = "deny(403)"
  priority        = 1000
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["198.51.100.0/24"]
    }
  }
}

resource "google_compute_region_security_policy_rule" "policy_elsewhere" {
  region          = "europe-west3"
  security_policy = "made-elsewhere"
  action          = "deny(403)"
  priority        = 1000
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["198.51.100.0/24"]
    }
  }
}
