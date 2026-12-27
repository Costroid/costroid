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

resource "google_compute_instance_template" "app" {
  name_prefix  = "app-"
  machine_type = "n2-standard-4"
  region       = "europe-west3"

  disk {
    source_image = "projects/debian-cloud/global/images/family/debian-12"
    disk_type    = "pd-balanced"
    disk_size_gb = 40
    boot         = true
  }

  disk {
    type         = "SCRATCH"
    disk_type    = "local-ssd"
    disk_size_gb = 375
    interface    = "NVME"
  }

  network_interface {
    network = "default"
    access_config {}
  }
}

# As the template says, with a public address.
resource "google_compute_instance_from_template" "app" {
  count                    = 2
  name                     = "app-${count.index}"
  zone                     = "europe-west3-a"
  source_instance_template = google_compute_instance_template.app.self_link_unique
}

# A smaller machine on Spot, with no public address.
resource "google_compute_instance_from_template" "small" {
  name                     = "small"
  zone                     = "europe-west3-b"
  source_instance_template = google_compute_instance_template.app.self_link_unique
  machine_type             = "n2-standard-2"

  network_interface {
    network = "default"
  }

  scheduling {
    preemptible         = true
    automatic_restart   = false
    on_host_maintenance = "TERMINATE"
    provisioning_model  = "SPOT"
  }
}

# A machine with a GPU, which the template does not have.
resource "google_compute_instance_from_template" "gpu" {
  name                     = "gpu"
  zone                     = "europe-west3-b"
  source_instance_template = google_compute_instance_template.app.self_link_unique
  machine_type             = "n1-standard-4"

  guest_accelerator {
    type  = "nvidia-tesla-t4"
    count = 1
  }

  scheduling {
    on_host_maintenance = "TERMINATE"
  }
}

# Disks of its own in place of the template's.
resource "google_compute_instance_from_template" "disks" {
  name                     = "disks"
  zone                     = "europe-west3-c"
  source_instance_template = google_compute_instance_template.app.self_link_unique

  boot_disk {
    initialize_params {
      image = "projects/debian-cloud/global/images/family/debian-12"
      size  = 100
    }
  }
}

resource "google_compute_region_instance_template" "windows" {
  name         = "windows"
  region       = "europe-west3"
  machine_type = "n2-custom-4-20480"

  disk {
    source_image = "projects/windows-cloud/global/images/family/windows-2022"
    disk_type    = "pd-ssd"
    boot         = true
  }

  network_interface {
    network = "default"
    access_config {
      network_tier = "STANDARD"
    }
  }
}

# From a template of the region, whose image sets the disk's size.
resource "google_compute_instance_from_template" "windows" {
  name                     = "windows"
  zone                     = "europe-west3-a"
  source_instance_template = google_compute_region_instance_template.windows.self_link
}

# From a template the plan does not hold.
resource "google_compute_instance_from_template" "elsewhere" {
  name                     = "elsewhere"
  zone                     = "europe-west3-a"
  source_instance_template = "projects/costroid-example/global/instanceTemplates/other"
}

# The same with its machine type set here.
resource "google_compute_instance_from_template" "sized" {
  name                     = "sized"
  zone                     = "europe-west3-a"
  source_instance_template = "projects/costroid-example/global/instanceTemplates/other"
  machine_type             = "e2-standard-2"
}

# Kept stopped: its disks alone are charged.
resource "google_compute_instance_from_template" "stopped" {
  name                     = "stopped"
  zone                     = "europe-west3-a"
  source_instance_template = google_compute_instance_template.app.self_link_unique
  desired_status           = "TERMINATED"
}
