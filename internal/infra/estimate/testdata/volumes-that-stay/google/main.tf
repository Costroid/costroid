terraform {
  required_providers {
    google = { source = "hashicorp/google" }
  }
}
provider "google" {
  project      = "example"
  region       = "europe-west3"
  zone         = "europe-west3-b"
  access_token = "invented"
}
resource "google_compute_instance" "replaced" {
  name         = "replaced-new"
  machine_type = "n2-standard-2"
  zone         = "europe-west3-b"
  boot_disk {
    auto_delete = false
    initialize_params {
      image = "https://www.googleapis.com/compute/v1/projects/debian-cloud/global/images/debian-12-v20261201"
      size  = 100
      type  = "pd-ssd"
    }
  }
  network_interface { network = "default" }
}
resource "google_compute_disk" "own" {
  name = "own"
  type = "pd-ssd"
  size = 100
  zone = "europe-west3-b"
}
resource "google_compute_address" "web" {
  name   = "web"
  region = "europe-west3"
}
