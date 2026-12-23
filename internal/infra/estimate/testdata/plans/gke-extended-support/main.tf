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

# A value only the apply tells.
resource "terraform_data" "later" {}

resource "google_container_cluster" "shop" {
  name                     = "shop"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  min_master_version       = "1.32"
  release_channel {
    channel = "EXTENDED"
  }
}

resource "google_container_cluster" "stock" {
  name                     = "stock"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  min_master_version       = "1.33.5-gke.1080000"
  release_channel {
    channel = "EXTENDED"
  }
}

resource "google_container_cluster" "orders" {
  name                     = "orders"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  min_master_version       = "1.34"
  release_channel {
    channel = "EXTENDED"
  }
}

resource "google_container_cluster" "archive" {
  name                     = "archive"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  min_master_version       = "1.31"
  release_channel {
    channel = "EXTENDED"
  }
}

resource "google_container_cluster" "oldest" {
  name                     = "oldest"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  min_master_version       = "1.29"
  release_channel {
    channel = "EXTENDED"
  }
}

resource "google_container_cluster" "newest" {
  name                     = "newest"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  min_master_version       = "1.38"
  release_channel {
    channel = "EXTENDED"
  }
}

resource "google_container_cluster" "latest" {
  name                     = "latest"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  min_master_version       = "latest"
  release_channel {
    channel = "EXTENDED"
  }
}

resource "google_container_cluster" "unstated" {
  name                     = "unstated"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  release_channel {
    channel = "EXTENDED"
  }
}

resource "google_container_cluster" "later" {
  name                     = "later"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  min_master_version       = terraform_data.later.output
  release_channel {
    channel = "EXTENDED"
  }
}

resource "google_container_cluster" "regular" {
  name                     = "regular"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  min_master_version       = "1.32"
  release_channel {
    channel = "REGULAR"
  }
}

resource "google_container_cluster" "no_channel" {
  name                     = "no-channel"
  location                 = "europe-west3"
  initial_node_count       = 1
  remove_default_node_pool = true
  deletion_protection      = false
  min_master_version       = "1.32"
}
