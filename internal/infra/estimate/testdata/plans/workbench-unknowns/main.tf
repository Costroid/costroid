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

resource "terraform_data" "machine" {
  input = "e2-standard-4"
}

resource "google_workbench_instance" "later" {
  name     = "later"
  location = "europe-west3-a"
  gce_setup {
    machine_type = terraform_data.machine.output
    boot_disk {
      disk_type = "PD_BALANCED"
    }
  }
}

# Google sells the C3 series, and Workbench has no fee for it. The H100 has a
# fee, and this release has no price for the GPU.
resource "google_workbench_instance" "series" {
  name     = "series"
  location = "europe-west3-a"
  gce_setup {
    machine_type = "c3-standard-4"
    accelerator_configs {
      type = "NVIDIA_H100_80GB"
    }
    boot_disk {
      disk_type = "HYPERDISK_BALANCED"
    }
    data_disks {
      disk_type = "HYPERDISK_BALANCED_HIGH_AVAILABILITY"
    }
    confidential_instance_config {
      confidential_instance_type = "SEV"
    }
  }
}

# The type of the boot disk is the one without a price here.
resource "google_workbench_instance" "boot" {
  name     = "boot"
  location = "europe-west3-a"
  gce_setup {
    machine_type      = "e2-standard-4"
    disable_public_ip = true
    boot_disk {
      disk_type = "HYPERDISK_BALANCED_HIGH_AVAILABILITY"
    }
    data_disks {
      disk_type = "PD_BALANCED"
    }
  }
}

# The type of the data disk is the one without a price here.
resource "google_workbench_instance" "data" {
  name          = "data"
  location      = "europe-west3-a"
  desired_state = "STOPPED"
  gce_setup {
    machine_type      = "e2-standard-4"
    disable_public_ip = true
    boot_disk {
      disk_type = "PD_BALANCED"
    }
    data_disks {
      disk_type = "HYPERDISK_BALANCED_HIGH_AVAILABILITY"
    }
  }
}
