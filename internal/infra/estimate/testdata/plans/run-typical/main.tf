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

# Ten million requests of 400 ms, one at a time: 4,000,000 seconds of one
# vCPU and 512 MiB.
resource "google_cloud_run_v2_service" "api" {
  name     = "api"
  location = "me-west1"
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
    }
  }
}

# Two instances stay warm, the larger of the two minimums. Each runs two
# containers, 2.5 vCPUs and 1.5 GiB together. The use states part of the
# month as busy, so the rest is idle.
resource "google_cloud_run_v2_service" "warm" {
  name     = "warm"
  location = "EUROPE-WEST3"
  scaling {
    min_instance_count = 1
  }
  template {
    scaling {
      min_instance_count = 2
      max_instance_count = 20
    }
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      resources {
        limits            = { cpu = "2", memory = "1Gi" }
        cpu_idle          = true
        startup_cpu_boost = true
      }
    }
    containers {
      name  = "proxy"
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      resources {
        limits = { cpu = "500m" }
      }
    }
  }
}

# Limits with no cpu_idle bill an instance for as long as it runs. The use
# is more than the one instance kept for the month.
resource "google_cloud_run_v2_service" "worker" {
  name     = "worker"
  location = "europe-west3"
  scaling {
    min_instance_count = 1
  }
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      resources {
        limits = { cpu = "1", memory = "2Gi" }
      }
    }
  }
}

# Scaled by hand: three instances, whatever the minimum says.
resource "google_cloud_run_v2_service" "manual" {
  name     = "manual"
  location = "me-west1"
  scaling {
    scaling_mode          = "MANUAL"
    manual_instance_count = 3
  }
  template {
    scaling {
      min_instance_count = 5
    }
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      resources {
        limits = { cpu = "1000m", memory = "768M" }
      }
    }
  }
}

resource "google_cloud_run_v2_job" "nightly" {
  name     = "nightly"
  location = "europe-west3"
  template {
    task_count = 4
    template {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
        resources {
          limits = { cpu = "2", memory = "4Gi" }
        }
      }
    }
  }
}

# The older resource states its scaling and billing in annotations.
resource "google_cloud_run_service" "legacy" {
  name     = "legacy"
  location = "europe-west3"
  template {
    metadata {
      annotations = {
        "autoscaling.knative.dev/minScale" = "1"
        "autoscaling.knative.dev/maxScale" = "4"
      }
    }
    spec {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
        resources {
          limits = { cpu = "1000m", memory = "256M" }
        }
      }
    }
  }
}

resource "google_cloud_run_service" "legacy_always" {
  name     = "legacy-always"
  location = "me-west1"
  metadata {
    annotations = {
      "run.googleapis.com/minScale" = "2"
    }
  }
  template {
    metadata {
      annotations = {
        "run.googleapis.com/cpu-throttling" = "false"
      }
    }
    spec {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      }
    }
  }
}

resource "google_cloud_run_service" "legacy_manual" {
  name     = "legacy-manual"
  location = "me-west1"
  metadata {
    annotations = {
      "run.googleapis.com/scalingMode"         = "manual"
      "run.googleapis.com/manualInstanceCount" = "2"
    }
  }
  template {
    metadata {
      annotations = {
        "autoscaling.knative.dev/minScale"  = "1"
        "run.googleapis.com/cpu-throttling" = "false"
      }
    }
    spec {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      }
    }
  }
}

# No limits: 1 vCPU and 512 MiB for each task.
resource "google_cloud_run_v2_job" "hourly" {
  name     = "hourly"
  location = "me-west1"

  template {
    template {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/app/web"
      }
    }
  }
}

# Google runs a delayed job when it has room, at a price of its own.
resource "google_cloud_run_v2_job" "delayed" {
  name     = "delayed"
  location = "europe-west3"

  template {
    delay_execution = true
    template {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/apps/report:1"
        resources {
          limits = {
            cpu    = "1"
            memory = "1Gi"
          }
        }
      }
    }
  }
}

# A volume on disk is charged by its size for as long as an instance runs.
resource "google_cloud_run_v2_service" "scratch" {
  name     = "scratch"
  location = "europe-west3"
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/apps/api:1"
      volume_mounts {
        name       = "scratch"
        mount_path = "/scratch"
      }
    }
    volumes {
      name = "scratch"
      empty_dir {
        medium     = "DISK"
        size_limit = "100Gi"
      }
    }
  }
}

resource "google_cloud_run_v2_job" "scratch" {
  name     = "scratch"
  location = "europe-west3"
  template {
    template {
      containers {
        image = "europe-west3-docker.pkg.dev/costroid-example/apps/report:1"
      }
      volumes {
        name = "scratch"
        empty_dir {
          medium     = "DISK"
          size_limit = "10Gi"
        }
      }
    }
  }
}

resource "google_cloud_run_v2_worker_pool" "scratch" {
  name     = "scratch"
  location = "europe-west3"
  template {
    containers {
      image = "europe-west3-docker.pkg.dev/costroid-example/apps/worker:1"
    }
    volumes {
      name = "scratch"
      empty_dir {
        medium     = "DISK"
        size_limit = "10Gi"
      }
    }
  }
}
