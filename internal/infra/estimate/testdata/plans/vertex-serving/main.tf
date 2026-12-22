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

# Its output is known only after the apply.
resource "terraform_data" "later" {
  input = "later"
}

resource "google_vertex_ai_deployment_resource_pool" "cpu" {
  region = "europe-west3"
  name   = "cpu"
  dedicated_resources {
    min_replica_count = 2
    max_replica_count = 6
    machine_spec {
      machine_type = "n2-standard-8"
    }
  }
}

resource "google_vertex_ai_deployment_resource_pool" "small" {
  region = "europe-west3"
  name   = "small"
  dedicated_resources {
    min_replica_count = 1
    max_replica_count = 1
    machine_spec {
      machine_type = "e2-standard-4"
    }
  }
}

resource "google_vertex_ai_deployment_resource_pool" "tel_aviv" {
  region = "me-west1"
  name   = "tel-aviv"
  dedicated_resources {
    min_replica_count = 1
    machine_spec {
      machine_type = "e2-standard-4"
    }
  }
}

resource "google_vertex_ai_deployment_resource_pool" "gpu" {
  region = "europe-west3"
  name   = "gpu"
  dedicated_resources {
    min_replica_count = 1
    machine_spec {
      machine_type      = "g2-standard-8"
      accelerator_type  = "NVIDIA_L4"
      accelerator_count = 1
    }
  }
}

resource "google_vertex_ai_deployment_resource_pool" "old_gpu" {
  region = "europe-west3"
  name   = "old-gpu"
  dedicated_resources {
    min_replica_count = 1
    machine_spec {
      machine_type      = "n1-standard-8"
      accelerator_type  = "NVIDIA_TESLA_T4"
      accelerator_count = 1
    }
  }
}

resource "google_vertex_ai_deployment_resource_pool" "a100" {
  region = "europe-west3"
  name   = "a100"
  dedicated_resources {
    min_replica_count = 1
    machine_spec {
      machine_type      = "g2-standard-8"
      accelerator_type  = "NVIDIA_H100_80GB"
      accelerator_count = 1
    }
  }
}

resource "google_vertex_ai_deployment_resource_pool" "unpriced" {
  region = "europe-west3"
  name   = "unpriced"
  dedicated_resources {
    min_replica_count = 1
    machine_spec {
      machine_type = "c4-standard-8"
    }
  }
}

resource "google_vertex_ai_deployment_resource_pool" "later" {
  region = "europe-west3"
  name   = "later"
  dedicated_resources {
    min_replica_count = 1
    machine_spec {
      machine_type = terraform_data.later.output
    }
  }
}

resource "google_vertex_ai_endpoint_with_model_garden_deployment" "picked" {
  location             = "europe-west3"
  publisher_model_name = "publishers/google/models/gemma3@gemma-3-1b-it"
  model_config {
    accept_eula = true
  }
  deploy_config {
    dedicated_resources {
      min_replica_count = 1
      max_replica_count = 3
      machine_spec {
        machine_type      = "g2-standard-12"
        accelerator_type  = "NVIDIA_L4"
        accelerator_count = 1
      }
    }
  }
}

resource "google_vertex_ai_endpoint_with_model_garden_deployment" "spot" {
  location             = "europe-west3"
  publisher_model_name = "publishers/google/models/gemma3@gemma-3-1b-it"
  model_config {
    accept_eula = true
  }
  deploy_config {
    dedicated_resources {
      min_replica_count = 1
      machine_spec {
        machine_type      = "g2-standard-12"
        accelerator_type  = "NVIDIA_L4"
        accelerator_count = 1
      }
      spot = true
    }
  }
}

resource "google_vertex_ai_endpoint_with_model_garden_deployment" "default" {
  location             = "europe-west3"
  publisher_model_name = "publishers/google/models/gemma3@gemma-3-1b-it"
  model_config {
    accept_eula = true
  }
}

resource "google_vertex_ai_index" "catalog" {
  region              = "europe-west3"
  display_name        = "catalog"
  index_update_method = "BATCH_UPDATE"
  metadata {
    config {
      dimensions                  = 256
      approximate_neighbors_count = 100
      algorithm_config {
        brute_force_config {}
      }
    }
  }
}

resource "google_vertex_ai_index" "stream" {
  region              = "europe-west3"
  display_name        = "stream"
  index_update_method = "STREAM_UPDATE"
  metadata {
    config {
      dimensions                  = 256
      approximate_neighbors_count = 100
      algorithm_config {
        brute_force_config {}
      }
    }
  }
}

resource "google_vertex_ai_index_endpoint" "main" {
  display_name            = "main"
  region                  = "europe-west3"
  public_endpoint_enabled = true
}

resource "google_vertex_ai_index_endpoint_deployed_index" "large" {
  index_endpoint    = google_vertex_ai_index_endpoint.main.id
  index             = google_vertex_ai_index.catalog.id
  deployed_index_id = "large"
  region            = "europe-west3"
  dedicated_resources {
    min_replica_count = 2
    max_replica_count = 4
    machine_spec {
      machine_type = "e2-standard-16"
    }
  }
}

resource "google_vertex_ai_index_endpoint_deployed_index" "later" {
  index_endpoint    = google_vertex_ai_index_endpoint.main.id
  index             = google_vertex_ai_index.catalog.id
  deployed_index_id = "later"
  region            = "europe-west3"
  dedicated_resources {
    min_replica_count = 1
    machine_spec {
      machine_type = terraform_data.later.output
    }
  }
}

resource "google_vertex_ai_index_endpoint_deployed_index" "small" {
  index_endpoint    = google_vertex_ai_index_endpoint.main.id
  index             = google_vertex_ai_index.catalog.id
  deployed_index_id = "small"
  region            = "europe-west3"
  dedicated_resources {
    min_replica_count = 1
    machine_spec {
      machine_type = "e2-standard-2"
    }
  }
}

resource "google_vertex_ai_index_endpoint_deployed_index" "automatic" {
  index_endpoint    = google_vertex_ai_index_endpoint.main.id
  index             = google_vertex_ai_index.catalog.id
  deployed_index_id = "automatic"
  region            = "europe-west3"
  automatic_resources {
    min_replica_count = 2
  }
}

resource "google_vertex_ai_feature_online_store" "bigtable" {
  name   = "bigtable"
  region = "europe-west3"
  bigtable {
    auto_scaling {
      min_node_count = 2
      max_node_count = 5
    }
  }
}

resource "google_vertex_ai_feature_online_store" "optimized" {
  name   = "optimized"
  region = "europe-west3"
  optimized {}
}

resource "google_vertex_ai_feature_online_store" "replicas" {
  name   = "replicas"
  region = "europe-west3"
  optimized {}
}

resource "google_vertex_ai_tensorboard" "main" {
  display_name = "main"
  region       = "europe-west3"

}

resource "google_vertex_ai_endpoint_with_model_garden_deployment" "later" {
  location             = "europe-west3"
  publisher_model_name = "publishers/google/models/gemma3@gemma-3-1b-it"
  model_config {
    accept_eula = true
  }
  deploy_config {
    dedicated_resources {
      min_replica_count = 1
      machine_spec {
        machine_type = terraform_data.later.output
      }
    }
  }
}

resource "google_vertex_ai_endpoint_with_model_garden_deployment" "cpu" {
  location             = "europe-west3"
  publisher_model_name = "publishers/google/models/gemma3@gemma-3-1b-it"
  model_config {
    accept_eula = true
  }
  deploy_config {
    dedicated_resources {
      min_replica_count = 1
      max_replica_count = 1
      machine_spec {
        machine_type = "e2-standard-4"
      }
    }
  }
}

resource "google_vertex_ai_tensorboard" "unstated" {
  display_name = "unstated"
  region       = "europe-west3"

}

resource "google_vertex_ai_endpoint" "main" {
  name         = "main"
  display_name = "main"
  location     = "europe-west3"
}
