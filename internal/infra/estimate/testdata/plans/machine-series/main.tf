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

locals {
  # Each of these runs at the standard price. The types that end in lssd, and
  # the z4d type, hold local SSD that the plan does not name.
  machines = {
    intel   = "c4-standard-4-lssd"
    arm     = "c4a-highmem-8"
    amd     = "c4d-standard-8-lssd"
    genoa   = "c3d-standard-8"
    custom  = "n4d-custom-4-16384"
    memory  = "m1-megamem-96"
    upgrade = "m2-ultramem-208"
    large   = "m4-ultramem-224"
    small   = "m4-megamem-28"
    storage = "z4d-highmem-8-highlssd"
  }
  spots = {
    amd    = "c4d-standard-8-lssd"
    memory = "m2-megamem-416"
  }
  # Google's pages read here do not list the local SSD of the first, and give
  # no price for the second.
  others = {
    sapphire = "c3-standard-4-lssd"
    gpus     = "a4-highgpu-8g"
  }
}

resource "google_compute_instance" "standard" {
  for_each     = merge(local.machines, local.others)
  name         = each.key
  machine_type = each.value
  zone         = "europe-west3-a"
  boot_disk {
    initialize_params {
      image = "projects/debian-cloud/global/images/debian-12-bookworm-v20261209"
      size  = 20
      type  = "hyperdisk-balanced"
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "spot" {
  for_each     = local.spots
  name         = "spot-${each.key}"
  machine_type = each.value
  zone         = "europe-west3-a"
  boot_disk {
    initialize_params {
      image = "projects/debian-cloud/global/images/debian-12-bookworm-v20261209"
      size  = 20
      type  = "hyperdisk-balanced"
    }
  }
  network_interface {
    network = "default"
  }
  scheduling {
    provisioning_model = "SPOT"
    preemptible        = true
    automatic_restart  = false
  }
}

resource "google_compute_instance_template" "web" {
  name         = "web"
  machine_type = "n4a-standard-2"
  disk {
    source_image = "projects/debian-cloud/global/images/debian-12-bookworm-arm64-v20261209"
    boot         = true
    disk_type    = "hyperdisk-balanced"
    disk_size_gb = 20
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
    instance_template = google_compute_instance_template.web.id
  }
}

resource "google_compute_reservation" "storage" {
  name = "storage"
  zone = "europe-west3-a"
  specific_reservation {
    count = 2
    instance_properties {
      machine_type = "c4a-standard-4-lssd"
    }
  }
}

resource "google_compute_reservation" "memory" {
  name = "memory"
  zone = "europe-west3-a"
  specific_reservation {
    count = 2
    instance_properties {
      machine_type = "m2-ultramem-208"
    }
  }
}

resource "google_container_cluster" "apps" {
  name                     = "apps"
  location                 = "europe-west3-a"
  remove_default_node_pool = true
  initial_node_count       = 1
}

resource "google_container_node_pool" "arm" {
  name       = "arm"
  cluster    = google_container_cluster.apps.id
  location   = "europe-west3-a"
  node_count = 2
  node_config {
    machine_type = "c4a-standard-4"
    spot         = true
    disk_size_gb = 50
    disk_type    = "hyperdisk-balanced"
  }
}

# Tier 1 networking, and a VM that Google deletes after a day.
resource "google_compute_instance" "fast_network" {
  name         = "fast-network"
  machine_type = "n2-standard-32"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-13"
      size  = 20
    }
  }
  network_interface {
    network  = "default"
    nic_type = "GVNIC"
  }
  network_performance_config {
    total_egress_bandwidth_tier = "TIER_1"
  }
}

resource "google_compute_instance" "one_day" {
  name         = "one-day"
  machine_type = "e2-standard-4"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-13"
      size  = 20
    }
  }
  network_interface {
    network = "default"
  }
  scheduling {
    instance_termination_action = "DELETE"
    max_run_duration {
      seconds = 86400
    }
  }
}

resource "google_compute_instance_template" "queued" {
  machine_type = "n2-standard-32"
  disk {
    source_image = "debian-cloud/debian-13"
    disk_size_gb = 20
  }
  network_interface {
    network  = "default"
    nic_type = "GVNIC"
  }
  network_performance_config {
    total_egress_bandwidth_tier = "TIER_1"
  }
  scheduling {
    provisioning_model          = "FLEX_START"
    instance_termination_action = "DELETE"
    automatic_restart           = false
    on_host_maintenance         = "TERMINATE"
    max_run_duration {
      seconds = 86400
    }
  }
}

resource "google_compute_instance_from_template" "queued" {
  name                     = "queued"
  zone                     = "europe-west3-a"
  source_instance_template = google_compute_instance_template.queued.self_link_unique
}

resource "google_compute_instance_group_manager" "queued" {
  name               = "queued"
  zone               = "europe-west3-a"
  base_instance_name = "queued"
  target_size        = 2
  version {
    instance_template = google_compute_instance_template.queued.self_link_unique
  }
}

# 112 GiB, by the price Google's page states for it.
resource "google_compute_instance" "compute_56" {
  name         = "compute-56"
  machine_type = "c2d-highcpu-56"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-13"
      size  = 20
    }
  }
  network_interface {
    network = "default"
  }
}
