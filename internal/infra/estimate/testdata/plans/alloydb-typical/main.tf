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

resource "google_alloydb_cluster" "main" {
  cluster_id = "main"
  location   = "europe-west3"

  network_config {
    network = "projects/costroid-example/global/networks/default"
  }
}

resource "google_alloydb_instance" "primary" {
  cluster       = google_alloydb_cluster.main.name
  instance_id   = "primary"
  instance_type = "PRIMARY"

  machine_config {
    cpu_count = 4
  }
}

resource "google_alloydb_instance" "zonal" {
  cluster           = google_alloydb_cluster.main.name
  instance_id       = "zonal"
  instance_type     = "PRIMARY"
  availability_type = "ZONAL"

  machine_config {
    cpu_count    = 8
    machine_type = "c4a-highmem-8-lssd"
  }
}

resource "google_alloydb_instance" "readers" {
  cluster       = google_alloydb_cluster.main.name
  instance_id   = "readers"
  instance_type = "READ_POOL"

  read_pool_config {
    node_count = 3
  }

  machine_config {
    cpu_count    = 16
    machine_type = "c4-highmem-16-lssd"
  }
}

resource "google_alloydb_instance" "largest" {
  cluster       = google_alloydb_cluster.main.name
  instance_id   = "largest"
  instance_type = "PRIMARY"

  machine_config {
    cpu_count    = 128
    machine_type = "n2-highmem-128"
  }
}

resource "google_alloydb_instance" "local" {
  cluster           = google_alloydb_cluster.main.name
  instance_id       = "local"
  instance_type     = "PRIMARY"
  availability_type = "ZONAL"

  machine_config {
    cpu_count    = 14
    machine_type = "z3-highmem-14-standardlssd"
  }
}

resource "google_alloydb_instance" "dense" {
  cluster           = google_alloydb_cluster.main.name
  instance_id       = "dense"
  instance_type     = "PRIMARY"
  availability_type = "REGIONAL"

  machine_config {
    cpu_count    = 8
    machine_type = "z3-highmem-8-highlssd"
  }
}

resource "google_alloydb_instance" "stopped" {
  cluster           = google_alloydb_cluster.main.name
  instance_id       = "stopped"
  instance_type     = "PRIMARY"
  activation_policy = "NEVER"

  machine_config {
    cpu_count = 2
  }
}

resource "google_alloydb_instance" "odd" {
  cluster       = google_alloydb_cluster.main.name
  instance_id   = "odd"
  instance_type = "PRIMARY"

  machine_config {
    cpu_count    = 4
    machine_type = "n4-highmem-4"
  }
}

# The cluster of this one is not in the plan, and its path names the region.
resource "google_alloydb_instance" "elsewhere" {
  cluster           = "projects/costroid-example/locations/me-west1/clusters/shared"
  instance_id       = "elsewhere"
  instance_type     = "PRIMARY"
  availability_type = "ZONAL"

  machine_config {
    cpu_count = 2
  }
}

resource "google_alloydb_user" "app" {
  cluster   = google_alloydb_cluster.main.name
  user_id   = "app"
  user_type = "ALLOYDB_BUILT_IN"
  password  = "invented"

  depends_on = [google_alloydb_instance.primary]
}

resource "google_alloydb_backup" "manual" {
  backup_id    = "manual"
  location     = "europe-west3"
  cluster_name = google_alloydb_cluster.main.name
}

# The usage file does not say what this one holds.
resource "google_alloydb_backup" "unstated" {
  backup_id    = "unstated"
  location     = "europe-west3"
  cluster_name = google_alloydb_cluster.main.name
}

resource "google_alloydb_cluster" "trial" {
  cluster_id = "trial"
  location   = "europe-west3"

  network_config {
    network = "projects/costroid-example/global/networks/default"
  }

  subscription_type = "TRIAL"
}

resource "google_alloydb_instance" "trial" {
  cluster       = google_alloydb_cluster.trial.name
  instance_id   = "trial"
  instance_type = "PRIMARY"

  machine_config {
    cpu_count = 8
  }
}

resource "google_alloydb_cluster" "standard" {
  cluster_id = "standard"
  location   = "europe-west3"

  network_config {
    network = "projects/costroid-example/global/networks/default"
  }

  subscription_type = "STANDARD"
}

resource "google_alloydb_instance" "standard" {
  cluster       = google_alloydb_cluster.standard.name
  instance_id   = "standard"
  instance_type = "PRIMARY"

  machine_config {
    cpu_count = 2
  }
}

# The type alone states the vCPUs.
resource "google_alloydb_instance" "typed" {
  cluster           = google_alloydb_cluster.main.name
  instance_id       = "typed"
  instance_type     = "SECONDARY"
  availability_type = "ZONAL"

  machine_config {
    machine_type = "n2-highmem-4"
  }
}
