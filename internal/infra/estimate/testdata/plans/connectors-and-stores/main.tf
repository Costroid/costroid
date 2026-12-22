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

resource "google_integration_connectors_connection" "pubsub" {
  name              = "pubsub"
  location          = "europe-west3"
  connector_version = "projects/costroid-example/locations/global/providers/gcp/connectors/pubsub/versions/1"
  node_config {
    min_node_count = 3
    max_node_count = 10
  }
}

resource "google_integration_connectors_connection" "zendesk" {
  name              = "zendesk"
  location          = "europe-west3"
  connector_version = "projects/costroid-example/locations/global/providers/zendesk/connectors/zendesk/versions/1"
  node_config {
    min_node_count = 2
    max_node_count = 10
  }
}

resource "google_integration_connectors_connection" "unstated" {
  name              = "unstated"
  location          = "europe-west3"
  connector_version = "projects/costroid-example/locations/global/providers/salesforce/connectors/salesforce/versions/1"

}

resource "google_integration_connectors_connection" "own" {
  name              = "own"
  location          = "europe-west3"
  connector_version = "projects/costroid-example/locations/global/providers/customconnector/connectors/orders/versions/1"
  node_config {
    min_node_count = 2
    max_node_count = 10
  }
}

resource "google_integration_connectors_connection" "paused" {
  name              = "paused"
  location          = "europe-west3"
  connector_version = "projects/costroid-example/locations/global/providers/zendesk/connectors/zendesk/versions/1"
  suspended         = true
  node_config {
    min_node_count = 2
    max_node_count = 10
  }
}

resource "google_integration_connectors_connection" "later" {
  name              = "later"
  location          = "europe-west3"
  connector_version = terraform_data.later.output
  node_config {
    min_node_count = 2
    max_node_count = 10
  }
}

resource "google_integration_connectors_connection" "bigquery" {
  name              = "bigquery"
  location          = "europe-west3"
  connector_version = "projects/costroid-example/locations/global/providers/gcp/connectors/bigquery/versions/1"
  node_config {
    min_node_count = 2
    max_node_count = 10
  }
}

resource "google_integrations_client" "main" {
  location = "europe-west3"
}

resource "google_integrations_client" "unstated" {
  location = "europe-west6"
}

resource "google_healthcare_dataset" "records" {
  name     = "records"
  location = "europe-west3"
}

resource "google_healthcare_fhir_store" "charts" {
  name    = "charts"
  dataset = google_healthcare_dataset.records.id
  version = "R4"
}

resource "google_healthcare_hl7_v2_store" "messages" {
  name    = "messages"
  dataset = google_healthcare_dataset.records.id

}

resource "google_healthcare_dicom_store" "images" {
  name    = "images"
  dataset = google_healthcare_dataset.records.id

}

resource "google_healthcare_fhir_store" "outside" {
  name    = "outside"
  dataset = "projects/costroid-example/locations/europe-west3/datasets/other"
  version = "R4"
}

resource "google_healthcare_hl7_v2_store" "outside" {
  name    = "outside"
  dataset = "projects/costroid-example/locations/europe-west3/datasets/other"

}

resource "google_healthcare_dicom_store" "outside" {
  name    = "outside"
  dataset = "projects/costroid-example/locations/europe-west3/datasets/other"

}

resource "google_spanner_instance" "global" {
  name         = "global"
  display_name = "global"
  config       = "nam6"
  num_nodes    = 1
  edition      = "ENTERPRISE_PLUS"
}

resource "google_spanner_instance" "plain" {
  name         = "plain"
  display_name = "plain"
  config       = "nam6"
  num_nodes    = 1

}

resource "google_spanner_instance" "later" {
  name         = "later"
  display_name = "later"
  config       = "nam6"
  num_nodes    = 1
  edition      = terraform_data.later.output
}

resource "google_spanner_instance_partition" "later" {
  name         = "later"
  display_name = "later"
  instance     = google_spanner_instance.later.name
  config       = "regional-europe-west3"
  node_count   = 1
}

resource "google_spanner_instance_partition" "nodes" {
  name         = "nodes"
  display_name = "nodes"
  instance     = google_spanner_instance.global.name
  config       = "regional-europe-west3"
  node_count   = 2
}

resource "google_spanner_instance_partition" "units" {
  name             = "units"
  display_name     = "units"
  instance         = google_spanner_instance.global.name
  config           = "regional-europe-west3"
  processing_units = 1000
}

resource "google_spanner_instance_partition" "scaled" {
  name         = "scaled"
  display_name = "scaled"
  instance     = google_spanner_instance.global.name
  config       = "regional-europe-west3"
  autoscaling_config {
    autoscaling_limits {
      min_nodes = 1
      max_nodes = 4
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

resource "google_spanner_instance_partition" "scaled_units" {
  name         = "scaled-units"
  display_name = "scaled-units"
  instance     = google_spanner_instance.global.name
  config       = "regional-europe-west3"
  autoscaling_config {
    autoscaling_limits {
      min_processing_units = 2000
      max_processing_units = 8000
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

resource "google_spanner_instance_partition" "scaled_nodes" {
  name         = "scaled-nodes"
  display_name = "scaled-nodes"
  instance     = google_spanner_instance.global.name
  config       = "regional-europe-west3"
  autoscaling_config {
    autoscaling_limits {
      min_nodes = 3
      max_nodes = 5
    }
    autoscaling_targets {
      high_priority_cpu_utilization_percent = 65
      storage_utilization_percent           = 90
    }
  }
}

resource "google_spanner_instance_partition" "wide" {
  name         = "wide"
  display_name = "wide"
  instance     = google_spanner_instance.global.name
  config       = "nam8"
  node_count   = 1
}

resource "google_spanner_instance_partition" "no_edition" {
  name         = "no-edition"
  display_name = "no-edition"
  instance     = google_spanner_instance.plain.name
  config       = "regional-europe-west3"
  node_count   = 1
}
