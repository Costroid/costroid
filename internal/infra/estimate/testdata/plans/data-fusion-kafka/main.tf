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

resource "google_data_fusion_instance" "pipelines" {
  name = "pipelines"
  type = "ENTERPRISE"
}

resource "google_data_fusion_instance" "trial" {
  name = "trial"
  type = "BASIC"
}

resource "google_data_fusion_instance" "team" {
  name = "team"
  type = "DEVELOPER"
}

resource "google_data_fusion_instance" "type_later" {
  name = "type-later"
  type = terraform_data.later.output
}

resource "google_dataproc_metastore_service" "small" {
  service_id = "small"
  location   = "europe-west3"

  scaling_config {
    instance_size = "SMALL"
  }

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "factor" {
  service_id = "factor"
  location   = "europe-west3"

  scaling_config {
    scaling_factor = 0.3
  }

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "busy" {
  service_id = "busy"
  location   = "europe-west3"

  scaling_config {
    autoscaling_config {
      autoscaling_enabled = true

      limit_config {
        min_scaling_factor = 2
        max_scaling_factor = 6
      }
    }
  }

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "quiet" {
  service_id = "quiet"
  location   = "europe-west3"

  scaling_config {
    autoscaling_config {
      autoscaling_enabled = true
    }
  }

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "enterprise" {
  service_id = "enterprise"
  location   = "europe-west3"
  tier       = "ENTERPRISE"

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "developer" {
  service_id = "developer"
  location   = "europe-west3"
  tier       = "DEVELOPER"

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "unsized" {
  service_id = "unsized"
  location   = "europe-west3"

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "unscaled" {
  service_id = "unscaled"
  location   = "europe-west3"

  scaling_config {
    autoscaling_config {
      autoscaling_enabled = false
    }
  }

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "regions" {
  service_id = "regions"
  location   = "nam7"

  scaling_config {
    instance_size = "LARGE"
  }

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "tier_later" {
  service_id = "tier_later"
  location   = "europe-west3"
  tier       = terraform_data.later.output

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "size_later" {
  service_id = "size_later"
  location   = "europe-west3"

  scaling_config {
    instance_size = terraform_data.later.output
  }

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "factor_later" {
  service_id = "factor_later"
  location   = "europe-west3"

  scaling_config {
    scaling_factor = terraform_data.later.output
  }

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_dataproc_metastore_service" "least_later" {
  service_id = "least_later"
  location   = "europe-west3"

  scaling_config {
    autoscaling_config {
      autoscaling_enabled = true

      limit_config {
        min_scaling_factor = terraform_data.later.output
      }
    }
  }

  hive_metastore_config {
    version = "3.1.2"
  }
}

resource "google_managed_kafka_cluster" "disk_later" {
  cluster_id = "disk_later"
  location   = "europe-west3"

  capacity_config {
    vcpu_count   = 3
    memory_bytes = 3221225472
  }

  broker_capacity_config {
    disk_size_gib = terraform_data.later.output
  }

  gcp_config {
    access_config {
      network_configs {
        subnet = "projects/costroid-example/regions/europe-west3/subnetworks/default"
      }
    }
  }
}

resource "google_managed_kafka_cluster" "orders" {
  cluster_id = "orders"
  location   = "europe-west3"

  capacity_config {
    vcpu_count   = 3
    memory_bytes = 3221225472
  }

  gcp_config {
    access_config {
      network_configs {
        subnet = "projects/costroid-example/regions/europe-west3/subnetworks/default"
      }
    }
  }
}

resource "google_managed_kafka_cluster" "events" {
  cluster_id = "events"
  location   = "europe-west3"

  capacity_config {
    vcpu_count   = 6
    memory_bytes = "24Gi"
  }

  broker_capacity_config {
    disk_size_gib = 500
  }

  gcp_config {
    access_config {
      network_configs {
        subnet = "projects/costroid-example/regions/europe-west3/subnetworks/default"
      }
    }
  }
}

resource "google_managed_kafka_cluster" "later" {
  cluster_id = "later"
  location   = "europe-west3"

  capacity_config {
    vcpu_count   = 3
    memory_bytes = terraform_data.later.output
  }

  gcp_config {
    access_config {
      network_configs {
        subnet = "projects/costroid-example/regions/europe-west3/subnetworks/default"
      }
    }
  }
}

resource "google_managed_kafka_connect_cluster" "sinks" {
  connect_cluster_id = "sinks"
  location           = "europe-west3"
  kafka_cluster      = google_managed_kafka_cluster.orders.id

  capacity_config {
    vcpu_count   = 12
    memory_bytes = 12884901888
  }

  gcp_config {
    access_config {
      network_configs {
        primary_subnet = "projects/costroid-example/regions/europe-west3/subnetworks/default"
      }
    }
  }
}
