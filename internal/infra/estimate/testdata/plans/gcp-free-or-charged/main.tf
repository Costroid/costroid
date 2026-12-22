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

# A fleet's features are free, but for the two with prices of their own.
resource "google_gke_hub_feature" "config" {
  name     = "configmanagement"
  location = "global"
}

resource "google_gke_hub_feature" "ingress" {
  name     = "multiclusteringress"
  location = "global"
  spec {
    multiclusteringress {
      config_membership = "projects/costroid-example/locations/global/memberships/main"
    }
  }
}

resource "google_gke_hub_feature" "mesh" {
  name     = "servicemesh"
  location = "global"
}

# A profile that makes a Cloud SQL instance makes a charged one.
resource "google_database_migration_service_connection_profile" "source" {
  location              = "europe-west3"
  connection_profile_id = "source"
  mysql {
    host     = "192.0.2.10"
    port     = 3306
    username = "migrator"
    password = "invented"
  }
}

resource "google_database_migration_service_connection_profile" "target" {
  location              = "europe-west3"
  connection_profile_id = "target"
  cloudsql {
    settings {
      database_version = "MYSQL_8_0"
      tier             = "db-custom-2-7680"
      source_id        = "projects/costroid-example/locations/europe-west3/connectionProfiles/source"
    }
  }
}

# A lake is free. Discovering the data of a zone takes compute.
resource "google_dataplex_lake" "main" {
  name     = "main"
  location = "europe-west3"
}

resource "google_dataplex_zone" "raw" {
  name     = "raw"
  location = "europe-west3"
  lake     = google_dataplex_lake.main.name
  type     = "RAW"
  discovery_spec {
    enabled = true
  }
  resource_spec {
    location_type = "SINGLE_REGION"
  }
}

resource "google_dataplex_zone" "curated" {
  name     = "curated"
  location = "europe-west3"
  lake     = google_dataplex_lake.main.name
  type     = "CURATED"
  discovery_spec {
    enabled = false
  }
  resource_spec {
    location_type = "SINGLE_REGION"
  }
}
