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

resource "google_compute_instance" "files" {
  name         = "files"
  machine_type = "e2-medium"
  boot_disk {
    initialize_params {
      image = "projects/windows-cloud/global/images/windows-server-2019-dc-v20261112"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "small" {
  name         = "small"
  machine_type = "g1-small"
  boot_disk {
    initialize_params {
      image = "windows-cloud/windows-2022-core"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "custom" {
  name         = "custom"
  machine_type = "n2-custom-6-24576"
  boot_disk {
    initialize_params {
      image = "windows-cloud/windows-2025"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "spot" {
  name         = "spot"
  machine_type = "n2-standard-4"
  boot_disk {
    initialize_params {
      image = "windows-cloud/windows-2022"
      size  = 100
      type  = "pd-ssd"
    }
  }
  scheduling {
    provisioning_model = "SPOT"
    preemptible        = true
    automatic_restart  = false
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "express" {
  name         = "express"
  machine_type = "n2-standard-4"
  boot_disk {
    initialize_params {
      image = "windows-sql-cloud/sql-exp-2022-win-2022"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "suse" {
  name         = "suse"
  machine_type = "n1-standard-4"
  boot_disk {
    initialize_params {
      image = "suse-cloud/sles-15"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "older" {
  name         = "older"
  machine_type = "n2-standard-8"
  boot_disk {
    initialize_params {
      image = "suse-cloud/sles-12-sp5-v20261020-x86-64"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance_template" "web" {
  name_prefix  = "web-"
  machine_type = "n2-standard-4"
  disk {
    source_image = "windows-cloud/windows-2022"
    disk_type    = "pd-ssd"
    disk_size_gb = 100
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance_group_manager" "web" {
  name               = "web"
  base_instance_name = "web"
  target_size        = 3
  version {
    instance_template = google_compute_instance_template.web.self_link_unique
  }
}

resource "google_compute_instance_template" "worker" {
  name_prefix  = "worker-"
  machine_type = "e2-small"
  disk {
    source_image = "suse-cloud/sles-15"
    disk_type    = "pd-ssd"
    disk_size_gb = 100
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_region_instance_group_manager" "worker" {
  name               = "worker"
  base_instance_name = "worker"
  target_size        = 2
  version {
    instance_template = google_compute_instance_template.worker.self_link_unique
  }
}
