terraform {
  required_providers {
    google = { source = "hashicorp/google", version = "8.12.0" }
  }
}

# No Google account: an invented token, which a plan with -refresh=false
# never sends.
provider "google" {
  project      = "costroid-example"
  region       = "me-west1"
  access_token = "invented-token"
}

# The application sets the region of its versions, not the provider.
resource "google_app_engine_application" "app" {
  project     = "costroid-example"
  location_id = "europe-west3"
}

resource "google_app_engine_firewall_rule" "office" {
  project      = google_app_engine_application.app.project
  priority     = 1000
  action       = "ALLOW"
  source_range = "192.0.2.0/24"
}

resource "google_app_engine_standard_app_version" "web" {
  service    = "web"
  version_id = "v1"
  runtime    = "python312"
  entrypoint {
    shell = "gunicorn main:app"
  }
  deployment {
    zip {
      source_url = "https://storage.googleapis.com/costroid-example/app.zip"
    }
  }
  instance_class = "F2"
  automatic_scaling {
    min_idle_instances = 1
    standard_scheduler_settings {
      min_instances = 2
    }
  }
}

resource "google_app_engine_standard_app_version" "jobs" {
  service    = "jobs"
  version_id = "v1"
  runtime    = "python312"
  entrypoint {
    shell = "gunicorn main:app"
  }
  deployment {
    zip {
      source_url = "https://storage.googleapis.com/costroid-example/app.zip"
    }
  }
  instance_class = "B4_1G"
  manual_scaling {
    instances = 1
  }
}

# No class and no instance that always runs.
resource "google_app_engine_standard_app_version" "api" {
  service    = "api"
  version_id = "v1"
  runtime    = "python312"
  entrypoint {
    shell = "gunicorn main:app"
  }
  deployment {
    zip {
      source_url = "https://storage.googleapis.com/costroid-example/app.zip"
    }
  }
}

resource "google_app_engine_standard_app_version" "batch" {
  service    = "batch"
  version_id = "v1"
  runtime    = "python312"
  entrypoint {
    shell = "gunicorn main:app"
  }
  deployment {
    zip {
      source_url = "https://storage.googleapis.com/costroid-example/app.zip"
    }
  }
  basic_scaling {
    max_instances = 5
  }
}

resource "google_app_engine_flexible_app_version" "flex" {
  service    = "flex"
  version_id = "v1"
  runtime    = "python"
  deployment {
    zip {
      source_url = "https://storage.googleapis.com/costroid-example/app.zip"
    }
  }
  liveness_check {
    path = "/"
  }
  readiness_check {
    path = "/"
  }
  resources {
    cpu       = 2
    memory_gb = 3.5
    disk_gb   = 20
  }
  automatic_scaling {
    min_total_instances = 2
    cpu_utilization {
      target_utilization = 0.6
    }
  }
}

resource "google_app_engine_flexible_app_version" "worker" {
  service    = "worker"
  version_id = "v1"
  runtime    = "python"
  deployment {
    zip {
      source_url = "https://storage.googleapis.com/costroid-example/app.zip"
    }
  }
  liveness_check {
    path = "/"
  }
  readiness_check {
    path = "/"
  }
  resources {
    cpu       = 1
    memory_gb = 2
  }
  manual_scaling {
    instances = 1
  }
}
