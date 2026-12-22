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

# What a value comes to is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_alloydb_cluster" "main" {
  cluster_id = "main"
  location   = "europe-west3"

  network_config {
    network = "projects/costroid-example/global/networks/default"
  }
}

resource "google_alloydb_instance" "cpus" {
  cluster       = google_alloydb_cluster.main.name
  instance_id   = "cpus"
  instance_type = "PRIMARY"

  machine_config {
    cpu_count = length(google_compute_network.seed.id) > 0 ? 4 : 2
  }
}

resource "google_alloydb_instance" "machine" {
  cluster       = google_alloydb_cluster.main.name
  instance_id   = "machine"
  instance_type = "PRIMARY"

  machine_config {
    cpu_count    = 4
    machine_type = length(google_compute_network.seed.id) > 0 ? "n2-highmem-4" : "c4-highmem-4-lssd"
  }
}

resource "google_alloydb_instance" "kind" {
  cluster           = google_alloydb_cluster.main.name
  instance_id       = "kind"
  instance_type     = "PRIMARY"
  availability_type = length(google_compute_network.seed.id) > 0 ? "ZONAL" : "REGIONAL"

  machine_config {
    cpu_count = 2
  }
}

resource "google_alloydb_instance" "policy" {
  cluster           = google_alloydb_cluster.main.name
  instance_id       = "policy"
  instance_type     = "PRIMARY"
  activation_policy = length(google_compute_network.seed.id) > 0 ? "NEVER" : "ALWAYS"

  machine_config {
    cpu_count = 2
  }
}

resource "google_alloydb_instance" "none" {
  cluster       = google_alloydb_cluster.main.name
  instance_id   = "none"
  instance_type = "PRIMARY"
}

resource "google_alloydb_instance" "readers" {
  cluster       = google_alloydb_cluster.main.name
  instance_id   = "readers"
  instance_type = "READ_POOL"

  read_pool_config {
    node_count = length(google_compute_network.seed.id) > 0 ? 2 : 1
  }

  machine_config {
    cpu_count = 2
  }
}

resource "google_alloydb_cluster" "paid" {
  cluster_id = "paid"
  location   = "europe-west3"

  network_config {
    network = "projects/costroid-example/global/networks/default"
  }

  subscription_type = length(google_compute_network.seed.id) > 0 ? "TRIAL" : "STANDARD"
}

resource "google_alloydb_instance" "paid" {
  cluster       = google_alloydb_cluster.paid.name
  instance_id   = "paid"
  instance_type = "PRIMARY"

  machine_config {
    cpu_count = 2
  }
}

resource "google_alloydb_cluster" "place" {
  cluster_id = "place"
  location   = length(google_compute_network.seed.id) > 0 ? "europe-west3" : "me-west1"

  network_config {
    network = "projects/costroid-example/global/networks/default"
  }
}

resource "google_alloydb_instance" "place" {
  cluster       = google_alloydb_cluster.place.name
  instance_id   = "place"
  instance_type = "PRIMARY"

  machine_config {
    cpu_count = 2
  }
}
