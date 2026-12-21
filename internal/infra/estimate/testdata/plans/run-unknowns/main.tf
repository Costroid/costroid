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

# Warm instances with no use stated are idle for the whole month.
resource "google_cloud_run_v2_service" "warm" {
  name     = "warm"
  location = "europe-west3"
  template {
    scaling {
      min_instance_count = 1
    }
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
    }
  }
}

resource "google_cloud_run_v2_service" "always" {
  name     = "always"
  location = "europe-west3"
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      resources {
        limits = { cpu = "1" }
      }
    }
  }
}

resource "google_cloud_run_v2_service" "gpu" {
  name     = "gpu"
  location = "europe-west3"
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      resources {
        limits = { cpu = "4", memory = "16Gi", "nvidia.com/gpu" = "1" }
      }
    }
    node_selector {
      accelerator = "nvidia-l4"
    }
  }
}

# No price tier is published for this place.
resource "google_cloud_run_v2_service" "elsewhere" {
  name     = "elsewhere"
  location = "europe-west99"
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
    }
  }
}

resource "google_cloud_run_v2_service" "several" {
  name     = "several"
  location = "global"
  multi_region_settings {
    regions = ["europe-west3", "me-west1"]
  }
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
    }
  }
}

# The memory is known after apply.
resource "google_compute_network" "seed" {
  name = "seed"
}

resource "google_cloud_run_v2_service" "sized" {
  name     = "sized"
  location = "europe-west3"
  scaling {
    min_instance_count = 1
  }
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      resources {
        limits   = { cpu = "1", memory = length(google_compute_network.seed.id) > 0 ? "1Gi" : "2Gi" }
        cpu_idle = true
      }
    }
  }
}

resource "google_cloud_run_v2_job" "nightly" {
  name     = "nightly"
  location = "europe-west3"
  template {
    template {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      }
    }
  }
}

resource "google_cloud_run_service" "legacy" {
  name     = "legacy"
  location = "europe-west3"
  template {
    spec {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      }
    }
  }
}

# A block of resources with no limits, and one with text that is none.
resource "google_cloud_run_v2_service" "unlimited" {
  name     = "unlimited"
  location = "europe-west3"
  scaling {
    min_instance_count = 1
  }
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      resources {
        cpu_idle = true
      }
    }
  }
}

resource "google_cloud_run_service" "misspelt" {
  name     = "misspelt"
  location = "europe-west3"
  template {
    metadata {
      annotations = {
        "autoscaling.knative.dev/minScale" = "1"
      }
    }
    spec {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
        resources {
          limits = { cpu = "1", memory = "512 MB" }
        }
      }
    }
  }
}

# How many instances stay warm is known after apply.
resource "google_cloud_run_v2_service" "counted" {
  name     = "counted"
  location = "europe-west3"

  template {
    scaling {
      min_instance_count = length(google_compute_network.seed.id) > 0 ? 1 : 2
    }
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
    }
  }
}

resource "google_cloud_run_service" "legacy_counted" {
  name     = "legacy-counted"
  location = "europe-west3"

  metadata {
    annotations = {
      "run.googleapis.com/minScale" = length(google_compute_network.seed.id) > 0 ? "1" : "2"
    }
  }

  template {
    spec {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      }
    }
  }
}

resource "google_cloud_run_v2_service" "by_hand" {
  name     = "by-hand"
  location = "europe-west3"

  scaling {
    scaling_mode          = "MANUAL"
    manual_instance_count = length(google_compute_network.seed.id) > 0 ? 1 : 2
  }
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
    }
  }
}

resource "google_cloud_run_service" "legacy_revision" {
  name     = "legacy-revision"
  location = "europe-west3"

  template {
    metadata {
      annotations = {
        "autoscaling.knative.dev/minScale" = length(google_compute_network.seed.id) > 0 ? "1" : "2"
      }
    }
    spec {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      }
    }
  }
}
