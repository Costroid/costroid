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

# Three rules of its own and the default one, which the plan states.
resource "google_compute_security_policy" "shop" {
  name = "shop"
  type = "CLOUD_ARMOR"

  rule {
    action   = "deny(403)"
    priority = 1000
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["198.51.100.0/24"]
      }
    }
  }
  rule {
    action   = "deny(403)"
    priority = 2000
    match {
      expr {
        expression = "evaluatePreconfiguredWaf('sqli-v33-stable')"
      }
    }
  }
  rule {
    action   = "throttle"
    priority = 3000
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
    rate_limit_options {
      conform_action = "allow"
      exceed_action  = "deny(429)"
      rate_limit_threshold {
        count        = 100
        interval_sec = 60
      }
    }
  }
  rule {
    action   = "allow"
    priority = 2147483647
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
  }

  recaptcha_options_config {
    redirect_site_key = "shop"
  }
}

# One rule stated here, and two in resources of their own. The second of them
# is the default rule, which the policy already counts.
resource "google_compute_security_policy" "assets" {
  name = "assets"
  type = "CLOUD_ARMOR_EDGE"

  rule {
    action   = "deny(403)"
    priority = 1000
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["198.51.100.0/24"]
      }
    }
  }
}

resource "google_compute_security_policy_rule" "assets" {
  security_policy = google_compute_security_policy.assets.name
  action          = "deny(403)"
  priority        = 2000
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["203.0.113.0/24"]
    }
  }
}

resource "google_compute_security_policy_rule" "assets_default" {
  security_policy = google_compute_security_policy.assets.name
  action          = "allow"
  priority        = 2147483647
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["*"]
    }
  }
}

resource "google_compute_region_security_policy" "portal" {
  name = "portal"
  type = "CLOUD_ARMOR"

  rules {
    action   = "deny(403)"
    priority = 1000
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["198.51.100.0/24"]
      }
    }
  }
}

resource "google_compute_region_security_policy_rule" "portal" {
  region          = "europe-west3"
  security_policy = google_compute_region_security_policy.portal.name
  action          = "deny(403)"
  priority        = 2000
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["203.0.113.0/24"]
    }
  }
}

# A policy with the default rule in a resource of its own, and one that states
# it.
resource "google_compute_region_security_policy" "admin" {
  name = "admin"
  type = "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "admin_default" {
  region          = "europe-west3"
  security_policy = google_compute_region_security_policy.admin.name
  action          = "deny(403)"
  priority        = 2147483647
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["*"]
    }
  }
}

resource "google_compute_region_security_policy" "intranet" {
  name = "intranet"
  type = "CLOUD_ARMOR"

  rules {
    action   = "allow"
    priority = 1000
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["10.0.0.0/8"]
      }
    }
  }
  rules {
    action   = "deny(403)"
    priority = 2147483647
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
  }
}

# A policy that filters packets in front of network load balancers.
resource "google_compute_region_security_policy" "packets" {
  name = "packets"
  type = "CLOUD_ARMOR_NETWORK"

  ddos_protection_config {
    ddos_protection = "ADVANCED_PREVIEW"
  }
}

resource "google_compute_region_security_policy_rule" "packets" {
  region          = "europe-west3"
  security_policy = google_compute_region_security_policy.packets.name
  action          = "deny"
  priority        = 1000
  network_match {
    src_ip_ranges = ["198.51.100.0/24"]
  }
}
