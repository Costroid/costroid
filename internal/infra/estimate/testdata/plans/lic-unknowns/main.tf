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

resource "google_compute_instance" "database" {
  name         = "database"
  machine_type = "n2-standard-4"
  boot_disk {
    initialize_params {
      image = "windows-sql-cloud/sql-std-2022-win-2022"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "redhat" {
  name         = "redhat"
  machine_type = "n2-standard-4"
  boot_disk {
    initialize_params {
      image = "rhel-cloud/rhel-9"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "sap" {
  name         = "sap"
  machine_type = "n2-standard-4"
  boot_disk {
    initialize_params {
      image = "suse-sap-cloud/sles-15-sp6-sap"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "leap" {
  name         = "leap"
  machine_type = "n2-standard-4"
  boot_disk {
    initialize_params {
      image = "opensuse-cloud/opensuse-leap-15-6"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "unread" {
  name         = "unread"
  machine_type = "n4-highcpu-4-lssd"
  boot_disk {
    initialize_params {
      image = "windows-cloud/windows-2022"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "unsold" {
  name         = "unsold"
  machine_type = "n2-standard-4"
  boot_disk {
    initialize_params {
      image = "suse-cloud/sles-12"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "unstated" {
  name         = "unstated"
  machine_type = "n2-standard-4"
  boot_disk {
    initialize_params {
      size = 100
      type = "pd-ssd"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_image" "golden" {
  name        = "golden"
  source_disk = "projects/costroid-example/zones/europe-west3-a/disks/golden"
}

resource "google_compute_instance_template" "own" {
  name_prefix  = "own-"
  machine_type = "n2-standard-4"
  disk {
    source_image = google_compute_image.golden.id
    disk_type    = "pd-ssd"
    disk_size_gb = 100
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_region_instance_group_manager" "own" {
  name               = "own"
  base_instance_name = "own"
  target_size        = 2
  version {
    instance_template = google_compute_instance_template.own.self_link_unique
  }
}

resource "google_compute_instance_template" "scaled" {
  name_prefix  = "scaled-"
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

resource "google_compute_region_instance_group_manager" "scaled" {
  name               = "scaled"
  base_instance_name = "scaled"
  version {
    instance_template = google_compute_instance_template.scaled.self_link_unique
  }
}

resource "google_container_cluster" "mixed" {
  name                     = "mixed"
  location                 = "europe-west3-a"
  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}

resource "google_container_node_pool" "windows" {
  name       = "windows"
  cluster    = google_container_cluster.mixed.id
  node_count = 1
  node_config {
    machine_type = "n2-standard-4"
    image_type   = "WINDOWS_LTSC_CONTAINERD"
  }
}
