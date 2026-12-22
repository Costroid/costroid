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

# The plan does not hold the application, so the provider's region stands in.
resource "terraform_data" "class" {
  input = "F2"
}

resource "google_app_engine_standard_app_version" "later" {
  service    = "later"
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
  instance_class = terraform_data.class.output
  automatic_scaling {
    standard_scheduler_settings {
      min_instances = 1
    }
  }
}

resource "google_app_engine_standard_app_version" "bundled" {
  service    = "bundled"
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
  app_engine_apis = true
}

resource "google_app_engine_flexible_app_version" "plain" {
  service    = "plain"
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
  automatic_scaling {
    cpu_utilization {
      target_utilization = 0.6
    }
  }
}

resource "google_app_engine_flexible_app_version" "stopped" {
  service    = "stopped"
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
  serving_status = "STOPPED"
  resources {
    cpu       = 1
    memory_gb = 2
    disk_gb   = 10
  }
  manual_scaling {
    instances = 1
  }
}

resource "terraform_data" "bundled" {
  input = true
}

resource "google_app_engine_standard_app_version" "services_later" {
  service    = "services-later"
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
  app_engine_apis = terraform_data.bundled.output
  automatic_scaling {
    min_idle_instances = 0
  }
}

resource "google_app_engine_standard_app_version" "mail" {
  service    = "mail"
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
  app_engine_bundled_services = ["BUNDLED_SERVICE_TYPE_MAIL"]
}

# One instance always runs, and the memory is left to Google.
resource "google_app_engine_flexible_app_version" "one" {
  service    = "one"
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
    cpu     = 1
    disk_gb = 10
  }
  automatic_scaling {
    min_total_instances = 1
    cpu_utilization {
      target_utilization = 0.6
    }
  }
}

resource "terraform_data" "size" {
  input = 2
}

resource "google_app_engine_flexible_app_version" "size_later" {
  service    = "size-later"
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
    cpu       = terraform_data.size.output
    memory_gb = 2
    disk_gb   = 10
  }
  automatic_scaling {
    min_total_instances = terraform_data.size.output
    cpu_utilization {
      target_utilization = 0.6
    }
  }
}
