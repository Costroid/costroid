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

# Three open places, and one VM that takes one of them. The VM that refuses a
# reservation takes none.
resource "google_compute_reservation" "open" {
  name = "open"
  zone = "europe-west3-a"
  specific_reservation {
    count = 3
    instance_properties {
      machine_type = "n2-standard-4"
    }
  }
}

resource "google_compute_instance" "app" {
  name         = "app"
  machine_type = "n2-standard-4"
  zone         = "europe-west3-a"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_instance" "apart" {
  name         = "apart"
  machine_type = "n2-standard-4"
  zone         = "europe-west3-a"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
    }
  }
  network_interface {
    network = "default"
  }
  reservation_affinity {
    type = "NO_RESERVATION"
  }
}

# Two places for the VMs that name them, both used.
resource "google_compute_reservation" "named" {
  name                          = "named"
  zone                          = "europe-west3-a"
  specific_reservation_required = true
  specific_reservation {
    count = 2
    instance_properties {
      machine_type = "e2-standard-4"
    }
  }
}

resource "google_compute_instance" "one" {
  name         = "one"
  machine_type = "e2-standard-4"
  zone         = "europe-west3-a"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
    }
  }
  network_interface {
    network = "default"
  }
  reservation_affinity {
    type = "SPECIFIC_RESERVATION"
    specific_reservation {
      key    = "compute.googleapis.com/reservation-name"
      values = ["named"]
    }
  }
}

resource "google_compute_instance" "two" {
  name         = "two"
  machine_type = "e2-standard-4"
  zone         = "europe-west3-a"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
    }
  }
  network_interface {
    network = "default"
  }
  reservation_affinity {
    type = "SPECIFIC_RESERVATION"
    specific_reservation {
      key    = "compute.googleapis.com/reservation-name"
      values = ["named"]
    }
  }
}

# A GPU and local SSDs beside the machine, and a machine type that brings its
# GPU.
resource "google_compute_reservation" "gpu" {
  name = "gpu"
  zone = "europe-west3-a"
  specific_reservation {
    count = 2
    instance_properties {
      machine_type = "n1-standard-4"
      guest_accelerators {
        accelerator_type  = "nvidia-tesla-t4"
        accelerator_count = 1
      }
      local_ssds {
        interface    = "NVME"
        disk_size_gb = 375
      }
      local_ssds {
        interface    = "NVME"
        disk_size_gb = 375
      }
    }
  }
}

resource "google_compute_reservation" "g2" {
  name = "g2"
  zone = "europe-west3-a"
  specific_reservation {
    count = 1
    instance_properties {
      machine_type = "g2-standard-4"
    }
  }
}

# Nothing here is priced.
resource "google_compute_reservation" "custom" {
  name = "custom"
  zone = "europe-west3-a"
  specific_reservation {
    count = 1
    instance_properties {
      machine_type = "n2-custom-4-20480"
      guest_accelerators {
        accelerator_type  = "nvidia-h100-80gb"
        accelerator_count = 1
      }
      local_ssds {
        interface    = "NVME"
        disk_size_gb = 375
      }
    }
  }
}

# The machine type of the reservation in zone b, and of the VM there, is not
# known yet.
resource "terraform_data" "machine" {
  input = "e2-standard-2"
}

resource "google_compute_instance" "later" {
  name         = "later"
  machine_type = terraform_data.machine.output
  zone         = "europe-west3-b"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_compute_reservation" "beside" {
  name = "beside"
  zone = "europe-west3-b"
  specific_reservation {
    count = 1
    instance_properties {
      machine_type = "e2-standard-2"
    }
  }
}

resource "google_compute_reservation" "template" {
  name = "template"
  zone = "europe-west3-c"
  specific_reservation {
    count                    = 1
    source_instance_template = "projects/costroid-example/global/instanceTemplates/base"
  }
}

# A VM with the GPU takes a place of the reservation with it, and the VM
# without one does not.
resource "google_compute_instance" "trainer" {
  name         = "trainer"
  machine_type = "n1-standard-4"
  zone         = "europe-west3-a"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
    }
  }
  network_interface {
    network = "default"
  }
  guest_accelerator {
    type  = "nvidia-tesla-t4"
    count = 1
  }
  scheduling {
    on_host_maintenance = "TERMINATE"
  }
  reservation_affinity {
    type = "ANY_RESERVATION"
  }
}

resource "google_compute_instance" "plain" {
  name         = "plain"
  machine_type = "n1-standard-4"
  zone         = "europe-west3-a"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-12"
      size  = 10
    }
  }
  network_interface {
    network = "default"
  }
}

# A place held for a VM that no resource of the plan is.
resource "google_compute_reservation" "held" {
  name                          = "held"
  zone                          = "europe-west3-a"
  specific_reservation_required = true
  specific_reservation {
    count = 1
    instance_properties {
      machine_type = "e2-standard-2"
      local_ssds {
        interface    = "NVME"
        disk_size_gb = 375
      }
    }
  }
}
