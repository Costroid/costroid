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

resource "google_compute_disk" "data" {
  name = "data"
  zone = "europe-west3-a"
  type = "pd-balanced"
  size = 100
}

resource "google_compute_instant_snapshot" "data" {
  name        = "data"
  zone        = "europe-west3-a"
  source_disk = google_compute_disk.data.self_link
}

resource "google_compute_region_disk" "pair" {
  name          = "pair"
  region        = "europe-west3"
  type          = "pd-ssd"
  size          = 100
  replica_zones = ["europe-west3-a", "europe-west3-b"]
}

resource "google_compute_region_instant_snapshot" "pair" {
  name        = "pair"
  region      = "europe-west3"
  source_disk = google_compute_region_disk.pair.self_link
}

# No snapshot price for a disk of this type, and no usage for the other.
resource "google_compute_disk" "throughput" {
  name = "throughput"
  zone = "europe-west3-a"
  type = "hyperdisk-throughput"
  size = 2048
}

resource "google_compute_instant_snapshot" "throughput" {
  name        = "throughput"
  zone        = "europe-west3-a"
  source_disk = google_compute_disk.throughput.self_link
}

resource "google_compute_instant_snapshot" "elsewhere" {
  name        = "elsewhere"
  zone        = "europe-west3-a"
  source_disk = "projects/costroid-example/zones/europe-west3-a/disks/elsewhere"
}

resource "google_compute_region_disk" "available" {
  name          = "available"
  region        = "europe-west3"
  type          = "hyperdisk-balanced-high-availability"
  size          = 100
  replica_zones = ["europe-west3-a", "europe-west3-b"]
}

resource "google_compute_region_instant_snapshot" "available" {
  name        = "available"
  region      = "europe-west3"
  source_disk = google_compute_region_disk.available.self_link
}
