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

resource "google_compute_region_instance_template" "web" {
  name_prefix  = "web-"
  region       = "europe-west3"
  machine_type = "n2-standard-4"

  disk {
    source_image = "debian-cloud/debian-12"
    disk_type    = "pd-balanced"
    disk_size_gb = 40
    boot         = true
  }

  network_interface {
    network = "default"
  }
}

resource "google_compute_region_instance_group_manager" "web" {
  name               = "web"
  region             = "europe-west3"
  base_instance_name = "web"
  target_size        = 6

  version {
    instance_template = google_compute_region_instance_template.web.self_link
  }
}

resource "google_compute_region_instance_template" "batch" {
  name         = "batch"
  region       = "europe-west3"
  machine_type = "e2-standard-2"

  disk {
    source_image = "debian-cloud/debian-12"
    boot         = true
  }

  network_interface {
    network = "default"
  }

  scheduling {
    preemptible        = true
    automatic_restart  = false
    provisioning_model = "SPOT"
  }
}

resource "google_compute_instance_group_manager" "batch" {
  name               = "batch"
  zone               = "europe-west3-b"
  base_instance_name = "batch"
  target_size        = 3

  version {
    instance_template = google_compute_region_instance_template.batch.id
  }
}

# No group of the plan runs this one.
resource "google_compute_region_instance_template" "spare" {
  name         = "spare"
  region       = "europe-west3"
  machine_type = "e2-standard-2"

  disk {
    source_image = "debian-cloud/debian-12"
    boot         = true
  }

  network_interface {
    network = "default"
  }
}
