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

# Google names some prices in another way in one region than in the next.

# Turin: "Compute optimized Instance Core", which is "Compute optimized Core"
# in Frankfurt.
resource "google_compute_instance" "turin" {
  name         = "turin"
  zone         = "europe-west12-a"
  machine_type = "c2-standard-4"
  boot_disk {
    initialize_params {
      image = "debian-cloud/debian-13"
      type  = "pd-balanced"
      size  = 20
    }
  }
  network_interface {
    network = "default"
  }
}

resource "google_workstations_workstation_config" "turin" {
  workstation_config_id  = "turin"
  workstation_cluster_id = "developers"
  location               = "europe-west12"

  host {
    gce_instance {
      machine_type = "c2-standard-4"
      pool_size    = 1
    }
  }
}

# Turin: "E2 Predefined Instance", which is "E2 Instance" in Frankfurt.
resource "google_vertex_ai_deployment_resource_pool" "turin" {
  region = "europe-west12"
  name   = "turin"
  dedicated_resources {
    min_replica_count = 1
    machine_spec {
      machine_type = "e2-standard-4"
    }
  }
}

# Tokyo: "in in asia-northeast1".
resource "google_cloud_run_v2_service" "tokyo" {
  name     = "tokyo"
  location = "asia-northeast1"
  template {
    scaling {
      min_instance_count = 1
      max_instance_count = 1
    }
    containers {
      image = "asia-northeast1-docker.pkg.dev/costroid-example/apps/api:1"
      resources {
        cpu_idle = false
        limits = {
          cpu    = "1"
          memory = "512Mi"
        }
      }
    }
  }
}

# Warsaw: a space before the name.
resource "google_vertex_ai_feature_online_store" "warsaw" {
  name   = "warsaw"
  region = "europe-central2"
  optimized {}
}

resource "google_vertex_ai_feature_online_store" "warsaw_bigtable" {
  name   = "warsaw_bigtable"
  region = "europe-central2"
  bigtable {
    auto_scaling {
      min_node_count = 1
      max_node_count = 2
    }
  }
}

# Alabama has no price tier, which billing by instance does not read.
resource "google_cloud_run_v2_service" "alabama" {
  name     = "alabama"
  location = "us-east7"
  template {
    scaling {
      min_instance_count = 1
      max_instance_count = 1
    }
    containers {
      image = "us-east7-docker.pkg.dev/costroid-example/apps/api:1"
      resources {
        cpu_idle = false
        limits = {
          cpu    = "1"
          memory = "512Mi"
        }
      }
    }
  }
}
