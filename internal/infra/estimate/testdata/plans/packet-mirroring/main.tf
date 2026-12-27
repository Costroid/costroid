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


resource "google_compute_packet_mirroring" "watched" {
  name = "watched"

  network {
    url = "projects/costroid-example/global/networks/invented"
  }

  collector_ilb {
    url = "projects/costroid-example/regions/europe-west3/forwardingRules/invented"
  }

  mirrored_resources {
    tags = ["watched"]
  }
}

resource "google_compute_packet_mirroring" "quiet" {
  name   = "quiet"
  region = "europe-west3"

  network {
    url = "projects/costroid-example/global/networks/invented"
  }

  collector_ilb {
    url = "projects/costroid-example/regions/europe-west3/forwardingRules/invented"
  }

  mirrored_resources {
    tags = ["quiet"]
  }
}

resource "google_compute_packet_mirroring" "off" {
  name   = "off"
  enable = "FALSE"

  network {
    url = "projects/costroid-example/global/networks/invented"
  }

  collector_ilb {
    url = "projects/costroid-example/regions/europe-west3/forwardingRules/invented"
  }

  mirrored_resources {
    tags = ["off"]
  }
}
