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

# Its output is known only after the apply.
resource "terraform_data" "later" {
  input = "later"
}

resource "google_lustre_instance" "tier_125" {
  instance_id                 = "tier-125"
  location                    = "europe-west3-a"
  filesystem                  = "scratch"
  capacity_gib                = "36000"
  network                     = "projects/costroid-example/global/networks/main"
  per_unit_storage_throughput = "125"
}

resource "google_lustre_instance" "tier_250" {
  instance_id                 = "tier-250"
  location                    = "europe-west3-a"
  filesystem                  = "scratch"
  capacity_gib                = "18000"
  network                     = "projects/costroid-example/global/networks/main"
  per_unit_storage_throughput = "250"
}

resource "google_lustre_instance" "tier_500" {
  instance_id                 = "tier-500"
  location                    = "europe-west3-a"
  filesystem                  = "scratch"
  capacity_gib                = "9000"
  network                     = "projects/costroid-example/global/networks/main"
  per_unit_storage_throughput = "500"
}

resource "google_lustre_instance" "tier_1000" {
  instance_id                 = "tier-1000"
  location                    = "europe-west3-a"
  filesystem                  = "scratch"
  capacity_gib                = "9000"
  network                     = "projects/costroid-example/global/networks/main"
  per_unit_storage_throughput = "1000"
}

resource "google_lustre_instance" "dynamic" {
  instance_id  = "dynamic"
  location     = "europe-west3-a"
  filesystem   = "scratch"
  capacity_gib = "472000"
  network      = "projects/costroid-example/global/networks/main"

  dynamic_tier_options {
    mode = "DEFAULT_CACHE"
  }
}

resource "google_lustre_instance" "tier_unstated" {
  instance_id  = "tier-unstated"
  location     = "europe-west3-a"
  filesystem   = "scratch"
  capacity_gib = "9000"
  network      = "projects/costroid-example/global/networks/main"
}

resource "google_lustre_instance" "tier_later" {
  instance_id                 = "tier-later"
  location                    = "europe-west3-a"
  filesystem                  = "scratch"
  capacity_gib                = "9000"
  network                     = "projects/costroid-example/global/networks/main"
  per_unit_storage_throughput = terraform_data.later.output
}

resource "google_compute_storage_pool" "standard" {
  name                          = "standard"
  zone                          = "europe-west3-a"
  storage_pool_type             = "hyperdisk-balanced"
  pool_provisioned_capacity_gb  = "10240"
  pool_provisioned_throughput   = "1024"
  capacity_provisioning_type    = "STANDARD"
  performance_provisioning_type = "STANDARD"
  pool_provisioned_iops         = "10000"
}

resource "google_compute_storage_pool" "advanced" {
  name                          = "advanced"
  zone                          = "europe-west3-a"
  storage_pool_type             = "https://www.googleapis.com/compute/v1/projects/costroid-example/zones/europe-west3-a/storagePoolTypes/hyperdisk-balanced"
  pool_provisioned_capacity_gb  = "20480"
  pool_provisioned_throughput   = "2048"
  capacity_provisioning_type    = "ADVANCED"
  performance_provisioning_type = "ADVANCED"
  pool_provisioned_iops         = "20000"
}

resource "google_compute_storage_pool" "mixed" {
  name                          = "mixed"
  zone                          = "europe-west3-a"
  storage_pool_type             = "hyperdisk-throughput"
  pool_provisioned_capacity_gb  = "10240"
  pool_provisioned_throughput   = "100"
  capacity_provisioning_type    = "ADVANCED"
  performance_provisioning_type = "STANDARD"
}

resource "google_compute_storage_pool" "kind_unstated" {
  name                         = "kind-unstated"
  zone                         = "europe-west3-a"
  storage_pool_type            = "hyperdisk-throughput"
  pool_provisioned_capacity_gb = "10240"
  pool_provisioned_throughput  = "180"
}

resource "google_compute_storage_pool" "iops_unstated" {
  name                          = "iops-unstated"
  zone                          = "europe-west3-a"
  storage_pool_type             = "hyperdisk-balanced"
  pool_provisioned_capacity_gb  = "10240"
  pool_provisioned_throughput   = "1024"
  capacity_provisioning_type    = "STANDARD"
  performance_provisioning_type = "STANDARD"
}

resource "google_compute_storage_pool" "other_type" {
  name                         = "other-type"
  zone                         = "europe-west3-a"
  storage_pool_type            = "hyperdisk-exapool"
  pool_provisioned_capacity_gb = "10240"
  pool_provisioned_throughput  = "1024"
}

resource "google_compute_disk" "in_pool" {
  name                   = "in-pool"
  type                   = "hyperdisk-balanced"
  zone                   = "europe-west3-a"
  size                   = 500
  provisioned_iops       = 6000
  provisioned_throughput = 300
  storage_pool           = google_compute_storage_pool.standard.id
}

resource "google_compute_instance" "in_pool" {
  name         = "in-pool"
  machine_type = "n4-standard-4"
  zone         = "europe-west3-a"

  boot_disk {
    initialize_params {
      image        = "debian-cloud/debian-12"
      type         = "hyperdisk-balanced"
      size         = 50
      storage_pool = google_compute_storage_pool.standard.id
    }
  }

  network_interface {
    network = "default"
  }
}
