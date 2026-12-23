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

# terraform.tfstate has a value for each setting that this configuration no
# longer states: the edition, the tier and the least number of instances.
resource "google_spanner_instance" "orders" {
  name         = "orders"
  display_name = "orders"
  config       = "regional-europe-west3"
  num_nodes    = 2
}

resource "google_dataproc_metastore_service" "tables" {
  service_id = "tables"
  location   = "europe-west3"

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_vpc_access_connector" "link" {
  name          = "link"
  region        = "europe-west3"
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
  max_instances = 8
}

resource "google_alloydb_instance" "reports" {
  cluster       = "projects/costroid-example/locations/europe-west3/clusters/reports"
  instance_id   = "reports"
  instance_type = "PRIMARY"

  machine_config {
    cpu_count = 2
  }
}
