terraform {
  required_providers {
    google = { source = "hashicorp/google", version = "8.12.0" }
  }
}

# No Google account: an invented token, which a plan with -refresh=false
# never sends.
provider "google" {
  project      = "costroid-example"
  region       = "us-central1"
  zone         = "us-central1-a"
  access_token = "invented-token"
}

# Google sells what runs in Iowa, South Carolina and Oregon by one SKU for the
# three, "E2 Instance Core running in Americas".
resource "google_compute_instance" "web" {
  name         = "web"
  machine_type = "e2-standard-2"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-13"
      type  = "pd-balanced"
      size  = 20
    }
  }
  network_interface {
    network = "default"
  }
}

# Google writes "(with free tier)" before the city here, and after it in
# Frankfurt.
resource "google_firestore_database" "orders" {
  name        = "orders"
  location_id = "us-central1"
  type        = "FIRESTORE_NATIVE"
}

# "Standard Storage US Regional".
resource "google_storage_bucket" "files" {
  name     = "costroid-example-files"
  location = "US-CENTRAL1"
}

# In its five oldest regions Google writes no city: "Static Ip Charge",
# "Extreme PD IOPS", "Storage PD Snapshot", "Storage Image" and "SSD backed
# Local Storage", which also starts the name of the price of a Spot VM's disk.
resource "google_compute_address" "spare" {
  name = "spare"
}

resource "google_compute_disk" "ledger" {
  name             = "ledger"
  type             = "pd-extreme"
  size             = 500
  provisioned_iops = 10000
}

resource "google_compute_snapshot" "ledger" {
  name              = "ledger"
  source_disk       = google_compute_disk.ledger.name
  storage_locations = ["us-central1"]
}

resource "google_compute_image" "base" {
  name              = "base"
  source_disk       = google_compute_disk.ledger.id
  storage_locations = ["us-central1"]
}

resource "google_compute_instance" "cache" {
  for_each     = toset(["STANDARD", "SPOT"])
  name         = "cache-${lower(each.key)}"
  machine_type = "n1-standard-4"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-13"
      type  = "pd-balanced"
      size  = 20
    }
  }
  scratch_disk {
    interface = "NVME"
  }
  network_interface {
    network = "default"
  }
  scheduling {
    provisioning_model  = each.key
    preemptible         = each.key == "SPOT"
    automatic_restart   = each.key == "STANDARD"
    on_host_maintenance = each.key == "STANDARD" ? "MIGRATE" : "TERMINATE"
  }
}
