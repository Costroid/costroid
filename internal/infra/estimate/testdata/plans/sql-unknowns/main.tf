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

resource "google_sql_database_instance" "plus" {
  name                = "plus"
  database_version    = "MYSQL_8_0"
  deletion_protection = false
  settings {
    tier    = "db-perf-optimized-N-4"
    edition = "ENTERPRISE_PLUS"
  }
}

resource "google_sql_database_instance" "mssql" {
  name                = "mssql"
  database_version    = "SQLSERVER_2022_STANDARD"
  root_password       = "invented-password"
  deletion_protection = false
  settings {
    tier    = "db-custom-2-7680"
    edition = "ENTERPRISE"
  }
}

resource "google_sql_database_instance" "unsaid" {
  name                = "unsaid"
  database_version    = "POSTGRES_15"
  deletion_protection = false
  settings {
    tier = "db-custom-2-8192"
  }
}
