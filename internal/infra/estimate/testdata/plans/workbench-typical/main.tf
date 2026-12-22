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

resource "google_workbench_instance" "notebook" {
  name     = "notebook"
  location = "europe-west3-a"
  gce_setup {
    machine_type      = "e2-standard-4"
    disable_public_ip = true
    boot_disk {
      disk_type = "PD_BALANCED"
    }
    data_disks {
      disk_type    = "PD_SSD"
      disk_size_gb = 200
    }
  }
}

# A GPU beside the machine, and the size of the data disk left to Google.
resource "google_workbench_instance" "gpu" {
  name     = "gpu"
  location = "europe-west3-a"
  gce_setup {
    machine_type = "n1-standard-4"
    accelerator_configs {
      type       = "NVIDIA_TESLA_T4"
      core_count = 2
    }
    boot_disk {
      disk_type    = "PD_STANDARD"
      disk_size_gb = 300
    }
    data_disks {
      disk_type = "PD_BALANCED"
    }
  }
}

# The machine type brings its GPU.
resource "google_workbench_instance" "g2" {
  name     = "g2"
  location = "europe-west3-a"
  gce_setup {
    machine_type      = "g2-standard-4"
    disable_public_ip = false
    boot_disk {
      disk_type = "PD_BALANCED"
    }
    data_disks {
      disk_type = "PD_BALANCED"
    }
  }
}

resource "google_workbench_instance" "stopped" {
  name          = "stopped"
  location      = "europe-west3-a"
  desired_state = "STOPPED"
  gce_setup {
    machine_type = "e2-standard-4"
    boot_disk {
      disk_type = "PD_BALANCED"
    }
    data_disks {
      disk_type = "PD_BALANCED"
    }
  }
}

# An accelerator that states no count is one GPU.
resource "google_workbench_instance" "one_gpu" {
  name     = "one-gpu"
  location = "europe-west3-a"
  gce_setup {
    machine_type      = "n1-standard-4"
    disable_public_ip = true
    accelerator_configs {
      type = "NVIDIA_TESLA_T4"
    }
    boot_disk {
      disk_type = "PD_BALANCED"
    }
    data_disks {
      disk_type = "PD_BALANCED"
    }
  }
}
