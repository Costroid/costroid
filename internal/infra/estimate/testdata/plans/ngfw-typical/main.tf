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

resource "google_compute_firewall_policy" "organization" {
  parent     = "organizations/123456789012"
  short_name = "organization"
}

resource "google_compute_firewall_policy_association" "organization" {
  firewall_policy   = google_compute_firewall_policy.organization.id
  attachment_target = "folders/123456789012"
  name              = "organization"
}

resource "google_compute_firewall_policy_rule" "addresses" {
  firewall_policy = google_compute_firewall_policy.organization.id
  priority        = 100
  action          = "allow"
  direction       = "INGRESS"

  match {
    src_ip_ranges = ["10.0.0.0/8"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_firewall_policy_rule" "countries" {
  firewall_policy = google_compute_firewall_policy.organization.id
  priority        = 200
  action          = "deny"
  direction       = "INGRESS"

  match {
    src_region_codes = ["KP"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_firewall_policy_with_rules" "large" {
  parent     = "folders/123456789012"
  short_name = "large"

  rule {
    priority  = 100
    action    = "allow"
    direction = "EGRESS"

    match {
      dest_fqdns = ["example.com"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }

  rule {
    priority               = 200
    action                 = "apply_security_profile_group"
    direction              = "INGRESS"
    security_profile_group = "//networksecurity.googleapis.com/organizations/123456789012/locations/global/securityProfileGroups/inspect"

    match {
      src_ip_ranges = ["0.0.0.0/0"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }
}

resource "google_compute_network_firewall_policy" "main" {
  name = "main"
}

resource "google_compute_network_firewall_policy_rule" "threats" {
  firewall_policy = google_compute_network_firewall_policy.main.name
  priority        = 100
  action          = "deny"
  direction       = "EGRESS"
  enable_logging  = true

  match {
    dest_threat_intelligences = ["iplist-known-malicious-ips"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_network_firewall_policy_rule" "inspect" {
  firewall_policy        = google_compute_network_firewall_policy.main.name
  priority               = 200
  action                 = "apply_security_profile_group"
  direction              = "INGRESS"
  security_profile_group = "//networksecurity.googleapis.com/organizations/123456789012/locations/global/securityProfileGroups/inspect"

  match {
    src_ip_ranges    = ["0.0.0.0/0"]
    src_region_codes = ["DE"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_network_firewall_policy_rule" "internal" {
  firewall_policy = google_compute_network_firewall_policy.main.name
  priority        = 300
  action          = "allow"
  direction       = "INGRESS"

  match {
    src_ip_ranges = ["10.0.0.0/8"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_network_firewall_policy_rule" "paused" {
  firewall_policy = google_compute_network_firewall_policy.main.name
  priority        = 400
  action          = "deny"
  direction       = "EGRESS"
  disabled        = true
  enable_logging  = true

  match {
    dest_fqdns = ["example.com"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_region_network_firewall_policy" "regional" {
  name   = "regional"
  region = "europe-west3"
}

resource "google_compute_region_network_firewall_policy_rule" "names" {
  firewall_policy = google_compute_region_network_firewall_policy.regional.name
  priority        = 100
  action          = "allow"
  direction       = "EGRESS"
  region          = "europe-west3"

  match {
    dest_fqdns = ["example.com"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_region_network_firewall_policy_rule" "internal" {
  firewall_policy = google_compute_region_network_firewall_policy.regional.name
  priority        = 200
  action          = "allow"
  direction       = "INGRESS"
  region          = "europe-west3"

  match {
    src_ip_ranges = ["10.0.0.0/8"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_network_firewall_policy_with_rules" "spoke" {
  name = "spoke"

  rule {
    priority       = 100
    action         = "deny"
    direction      = "EGRESS"
    enable_logging = true

    match {
      dest_region_codes = ["KP"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }

  rule {
    priority  = 200
    action    = "allow"
    direction = "INGRESS"

    match {
      src_ip_ranges = ["10.0.0.0/8"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }
}

resource "google_compute_network_firewall_policy_with_rules" "plain" {
  name = "plain"

  rule {
    priority  = 100
    action    = "allow"
    direction = "INGRESS"

    match {
      src_ip_ranges = ["10.0.0.0/8"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }

  rule {
    priority       = 200
    action         = "deny"
    direction      = "EGRESS"
    disabled       = true
    enable_logging = true

    match {
      dest_fqdns = ["example.com"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }
}

resource "google_compute_region_network_firewall_policy_with_rules" "inspected" {
  name   = "inspected"
  region = "europe-west3"

  rule {
    priority               = 100
    action                 = "apply_security_profile_group"
    direction              = "INGRESS"
    security_profile_group = "//networksecurity.googleapis.com/organizations/123456789012/locations/global/securityProfileGroups/inspect"

    match {
      src_threat_intelligences = ["iplist-tor-exit-nodes"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }
}

resource "google_network_security_firewall_endpoint" "main" {
  name               = "inspect"
  parent             = "organizations/123456789012"
  location           = "europe-west3-a"
  billing_project_id = "costroid-example"
}
