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

resource "google_dataflow_job" "batch" {
  name              = "batch"
  region            = "europe-west3"
  template_gcs_path = "gs://dataflow-templates-europe-west3/latest/Word_Count"
  temp_gcs_location = "gs://costroid-example/tmp"

}

resource "google_dataflow_job" "streaming" {
  name                    = "streaming"
  region                  = "europe-west3"
  template_gcs_path       = "gs://dataflow-templates-europe-west3/latest/Word_Count"
  temp_gcs_location       = "gs://costroid-example/tmp"
  enable_streaming_engine = true
}

resource "google_dataflow_job" "by_data" {
  name                    = "by-data"
  region                  = "europe-west3"
  template_gcs_path       = "gs://dataflow-templates-europe-west3/latest/Word_Count"
  temp_gcs_location       = "gs://costroid-example/tmp"
  enable_streaming_engine = true
}

resource "google_dataflow_job" "workers" {
  name              = "workers"
  region            = "europe-west3"
  template_gcs_path = "gs://dataflow-templates-europe-west3/latest/Word_Count"
  temp_gcs_location = "gs://costroid-example/tmp"

}

resource "google_dataflow_job" "nothing_stated" {
  name              = "nothing-stated"
  region            = "europe-west3"
  template_gcs_path = "gs://dataflow-templates-europe-west3/latest/Word_Count"
  temp_gcs_location = "gs://costroid-example/tmp"

}

resource "google_dataflow_job" "engine_later" {
  name                    = "engine-later"
  region                  = "europe-west3"
  template_gcs_path       = "gs://dataflow-templates-europe-west3/latest/Word_Count"
  temp_gcs_location       = "gs://costroid-example/tmp"
  enable_streaming_engine = terraform_data.later.output == "later"
}

resource "google_dataflow_job" "elsewhere" {
  name              = "elsewhere"
  region            = "mars-west1"
  template_gcs_path = "gs://dataflow-templates-europe-west3/latest/Word_Count"
  temp_gcs_location = "gs://costroid-example/tmp"

}

resource "google_dataflow_flex_template_job" "flex" {
  name                    = "flex"
  region                  = "europe-west3"
  container_spec_gcs_path = "gs://costroid-example/flex.json"
}

resource "google_datastream_stream" "orders" {
  stream_id    = "orders"
  location     = "europe-west3"
  display_name = "orders"
  source_config {
    source_connection_profile = "projects/costroid-example/locations/europe-west3/connectionProfiles/source"
    mysql_source_config {}
  }
  destination_config {
    destination_connection_profile = "projects/costroid-example/locations/europe-west3/connectionProfiles/target"
    gcs_destination_config {
      json_file_format {}
    }
  }
  backfill_none {}
}

resource "google_datastream_stream" "unstated" {
  stream_id    = "unstated"
  location     = "europe-west3"
  display_name = "unstated"
  source_config {
    source_connection_profile = "projects/costroid-example/locations/europe-west3/connectionProfiles/source"
    mysql_source_config {}
  }
  destination_config {
    destination_connection_profile = "projects/costroid-example/locations/europe-west3/connectionProfiles/target"
    gcs_destination_config {
      json_file_format {}
    }
  }
  backfill_none {}
}

resource "google_database_migration_service_connection_profile" "oracle" {
  location              = "europe-west3"
  connection_profile_id = "oracle"
  oracle {
    host             = "10.0.0.2"
    port             = 1521
    username         = "migrate"
    password         = "invented"
    database_service = "orders"
    static_service_ip_connectivity {}
  }
}

resource "google_database_migration_service_connection_profile" "mysql" {
  location              = "europe-west3"
  connection_profile_id = "mysql"
  mysql {
    host     = "10.0.0.3"
    port     = 3306
    username = "migrate"
    password = "invented"
  }
}

resource "google_database_migration_service_connection_profile" "target" {
  location              = "europe-west3"
  connection_profile_id = "target"
  cloudsql {
    settings {
      database_version = "POSTGRES_16"
      tier             = "db-custom-2-7680"
      source_id        = "projects/costroid-example/locations/europe-west3/connectionProfiles/oracle"
    }
  }
}

resource "google_database_migration_service_migration_job" "from_oracle" {
  location         = "europe-west3"
  migration_job_id = "from-oracle"
  type             = "CONTINUOUS"
  source           = google_database_migration_service_connection_profile.oracle.name
  destination      = google_database_migration_service_connection_profile.target.name
}

# A second job, whose changes start at the first step of their price again.
resource "google_database_migration_service_migration_job" "from_oracle_again" {
  location         = "europe-west3"
  migration_job_id = "from-oracle-again"
  type             = "CONTINUOUS"
  source           = google_database_migration_service_connection_profile.oracle.name
  destination      = google_database_migration_service_connection_profile.target.name
}

resource "google_database_migration_service_migration_job" "from_mysql" {
  location         = "europe-west3"
  migration_job_id = "from-mysql"
  type             = "CONTINUOUS"
  source           = google_database_migration_service_connection_profile.mysql.name
  destination      = google_database_migration_service_connection_profile.target.name
}

resource "google_database_migration_service_migration_job" "from_elsewhere" {
  location         = "europe-west3"
  migration_job_id = "from-elsewhere"
  type             = "CONTINUOUS"
  source           = "projects/other/locations/europe-west3/connectionProfiles/source"
  destination      = google_database_migration_service_connection_profile.target.name
}

resource "google_storage_transfer_job" "buckets" {
  description = "buckets"
  transfer_spec {
    gcs_data_source {
      bucket_name = "costroid-source"
    }
    gcs_data_sink {
      bucket_name = "costroid-example"
    }
  }
  schedule {
    schedule_start_date {
      year  = 2026
      month = 12
      day   = 1
    }
  }
}

resource "google_storage_transfer_job" "from_files" {
  description = "from_files"
  transfer_spec {
    posix_data_source {
      root_directory = "/srv"
    }
    gcs_data_sink {
      bucket_name = "costroid-example"
    }
  }
  schedule {
    schedule_start_date {
      year  = 2026
      month = 12
      day   = 1
    }
  }
}

resource "google_storage_transfer_job" "to_files" {
  description = "to_files"
  transfer_spec {
    gcs_data_source {
      bucket_name = "costroid-source"
    }
    posix_data_sink {
      root_directory = "/srv"
    }
  }
  schedule {
    schedule_start_date {
      year  = 2026
      month = 12
      day   = 1
    }
  }
}

resource "google_storage_transfer_job" "public_s3" {
  description = "public_s3"
  transfer_spec {
    aws_s3_data_source {
      bucket_name = "costroid-s3"
      role_arn    = "arn:aws:iam::123456789012:role/transfer"
    }
    gcs_data_sink {
      bucket_name = "costroid-example"
    }
  }
  schedule {
    schedule_start_date {
      year  = 2026
      month = 12
      day   = 1
    }
  }
}

resource "google_storage_transfer_job" "private_s3" {
  description = "private_s3"
  transfer_spec {
    aws_s3_data_source {
      bucket_name             = "costroid-s3"
      role_arn                = "arn:aws:iam::123456789012:role/transfer"
      managed_private_network = true
    }
    gcs_data_sink {
      bucket_name = "costroid-example"
    }
  }
  schedule {
    schedule_start_date {
      year  = 2026
      month = 12
      day   = 1
    }
  }
}

resource "google_data_loss_prevention_job_trigger" "nightly" {
  parent = "projects/costroid-example"
  triggers {
    schedule {
      recurrence_period_duration = "86400s"
    }
  }
  inspect_job {
    actions {
      deidentify {
        cloud_storage_output = "gs://costroid-example/clean/"
      }
    }
    storage_config {
      cloud_storage_options {
        file_set {
          url = "gs://costroid-example/in/"
        }
      }
    }
  }
}

resource "google_data_loss_prevention_job_trigger" "inspect_only" {
  parent = "projects/costroid-example"
  triggers {
    schedule {
      recurrence_period_duration = "86400s"
    }
  }
  inspect_job {
    actions {
      pub_sub {
        topic = "projects/costroid-example/topics/findings"
      }
    }
    storage_config {
      cloud_storage_options {
        file_set {
          url = "gs://costroid-example/in/"
        }
      }
    }
  }
}

resource "google_data_loss_prevention_job_trigger" "hybrid" {
  parent = "projects/costroid-example"
  triggers {
    schedule {
      recurrence_period_duration = "86400s"
    }
  }
  inspect_job {
    actions {
      pub_sub {
        topic = "projects/costroid-example/topics/findings"
      }
    }
    storage_config {
      hybrid_options {
        description = "from a pipeline"
      }
    }
  }
}

resource "google_data_loss_prevention_discovery_config" "tables" {
  parent            = "projects/costroid-example/locations/europe-west3"
  location          = "europe-west3"
  status            = "RUNNING"
  inspect_templates = ["projects/costroid-example/inspectTemplates/basic"]
  targets {
    big_query_target {
      filter {
        other_tables {}
      }
    }
  }
}
