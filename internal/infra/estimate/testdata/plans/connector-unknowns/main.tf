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

resource "terraform_data" "input" {
  input = { place = "europe-west3", tier = "STANDARD_HA", mode = "READ_REPLICAS_ENABLED", size = 5, machine = "e2-micro", count = 3 }
}

resource "google_vpc_access_connector" "placeless" {
  name          = "placeless"
  region        = terraform_data.input.output.place
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
}

resource "google_vpc_access_connector" "machine_later" {
  name          = "machine-later"
  region        = "europe-west3"
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
  machine_type  = terraform_data.input.output.machine
}

resource "google_vpc_access_connector" "count_later" {
  name          = "count-later"
  region        = "europe-west3"
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
  min_instances = terraform_data.input.output.count
  max_instances = 6
}

resource "google_vpc_access_connector" "throughput_later" {
  name           = "throughput-later"
  region         = "europe-west3"
  network        = "default"
  ip_cidr_range  = "10.8.0.0/28"
  min_throughput = terraform_data.input.output.count * 100
  max_throughput = 800
}

resource "google_vpc_access_connector" "other" {
  name          = "other"
  region        = "europe-west3"
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
  machine_type  = "e2-highcpu-2"
}

resource "google_vpc_access_connector" "told" {
  name          = "told"
  region        = "europe-west3"
  network       = "default"
  ip_cidr_range = "10.8.0.0/28"
  min_instances = terraform_data.input.output.count
  max_instances = 6
}
