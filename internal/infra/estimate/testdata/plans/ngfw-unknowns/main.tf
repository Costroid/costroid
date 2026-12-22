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

# No usage is stated. Each feature of the Standard tier by itself.
resource "google_compute_network_firewall_policy" "main" {
  name = "main"
}

resource "google_compute_network_firewall_policy_rule" "dest_fqdns" {
  firewall_policy = google_compute_network_firewall_policy.main.name
  priority        = 100
  action          = "deny"
  direction       = "EGRESS"

  match {
    dest_fqdns = ["example.com"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_network_firewall_policy_rule" "src_fqdns" {
  firewall_policy = google_compute_network_firewall_policy.main.name
  priority        = 200
  action          = "deny"
  direction       = "INGRESS"

  match {
    src_fqdns = ["example.com"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_network_firewall_policy_rule" "dest_region_codes" {
  firewall_policy = google_compute_network_firewall_policy.main.name
  priority        = 300
  action          = "deny"
  direction       = "EGRESS"

  match {
    dest_region_codes = ["KP"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_network_firewall_policy_rule" "src_region_codes" {
  firewall_policy = google_compute_network_firewall_policy.main.name
  priority        = 400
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

resource "google_compute_network_firewall_policy_rule" "dest_threat_intelligences" {
  firewall_policy = google_compute_network_firewall_policy.main.name
  priority        = 500
  action          = "deny"
  direction       = "EGRESS"

  match {
    dest_threat_intelligences = ["iplist-known-malicious-ips"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_network_firewall_policy_rule" "src_threat_intelligences" {
  firewall_policy = google_compute_network_firewall_policy.main.name
  priority        = 600
  action          = "deny"
  direction       = "INGRESS"

  match {
    src_threat_intelligences = ["iplist-tor-exit-nodes"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_firewall_policy_rule" "names" {
  firewall_policy = "123456789012"
  priority        = 100
  action          = "deny"
  direction       = "EGRESS"

  match {
    dest_fqdns = ["example.com"]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}

resource "google_compute_region_network_firewall_policy_rule" "names" {
  firewall_policy = "regional"
  priority        = 100
  action          = "deny"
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

resource "google_compute_network_firewall_policy_with_rules" "dest_fqdns" {
  name = "dest-fqdns"

  rule {
    priority  = 100
    action    = "deny"
    direction = "EGRESS"

    match {
      dest_fqdns = ["example.com"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }
}

resource "google_compute_network_firewall_policy_with_rules" "src_fqdns" {
  name = "src-fqdns"

  rule {
    priority  = 100
    action    = "deny"
    direction = "INGRESS"

    match {
      src_fqdns = ["example.com"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }
}

resource "google_compute_network_firewall_policy_with_rules" "dest_region_codes" {
  name = "dest-region-codes"

  rule {
    priority  = 100
    action    = "deny"
    direction = "EGRESS"

    match {
      dest_region_codes = ["KP"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }
}

resource "google_compute_network_firewall_policy_with_rules" "src_region_codes" {
  name = "src-region-codes"

  rule {
    priority  = 100
    action    = "deny"
    direction = "INGRESS"

    match {
      src_region_codes = ["KP"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }
}

resource "google_compute_network_firewall_policy_with_rules" "dest_threat_intelligences" {
  name = "dest-threat-intelligences"

  rule {
    priority  = 100
    action    = "deny"
    direction = "EGRESS"

    match {
      dest_threat_intelligences = ["iplist-known-malicious-ips"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }
}

resource "google_compute_network_firewall_policy_with_rules" "src_threat_intelligences" {
  name = "src-threat-intelligences"

  rule {
    priority  = 100
    action    = "deny"
    direction = "INGRESS"

    match {
      src_threat_intelligences = ["iplist-tor-exit-nodes"]

      layer4_config {
        ip_protocol = "tcp"
        ports       = ["443"]
      }
    }
  }
}

# The names are known after apply.
resource "google_compute_network_firewall_policy_rule" "later" {
  firewall_policy = google_compute_network_firewall_policy.main.name
  priority        = 900
  action          = "deny"
  direction       = "EGRESS"

  match {
    dest_fqdns = [terraform_data.known_later.id]

    layer4_configs {
      ip_protocol = "tcp"
      ports       = ["443"]
    }
  }
}
