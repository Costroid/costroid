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

resource "google_sql_database_instance" "orders" {
  name                = "orders"
  database_version    = "POSTGRES_12"
  deletion_protection = false
  settings {
    tier              = "db-custom-4-15360"
    edition           = "ENTERPRISE"
    availability_type = "ZONAL"
  }
}

resource "google_sql_database_instance" "shop" {
  name                = "shop"
  database_version    = "MYSQL_5_7"
  deletion_protection = false
  settings {
    tier              = "db-custom-2-7680"
    edition           = "ENTERPRISE"
    availability_type = "REGIONAL"
  }
}

resource "google_sql_database_instance" "ledger" {
  name                = "ledger"
  database_version    = "POSTGRES_9_6"
  deletion_protection = false
  settings {
    tier              = "db-custom-1-3840"
    edition           = "ENTERPRISE"
    availability_type = "ZONAL"
  }
}

resource "google_sql_database_instance" "stock" {
  name                = "stock"
  database_version    = "POSTGRES_13"
  deletion_protection = false
  settings {
    tier              = "db-custom-8-30720"
    edition           = "ENTERPRISE"
    availability_type = "REGIONAL"
  }
}

resource "google_sql_database_instance" "reports" {
  name                = "reports"
  database_version    = "POSTGRES_13"
  deletion_protection = false
  settings {
    tier              = "db-g1-small"
    edition           = "ENTERPRISE"
    availability_type = "REGIONAL"
  }
}

resource "google_sql_database_instance" "wiki" {
  name                = "wiki"
  database_version    = "MYSQL_5_6"
  deletion_protection = false
  settings {
    tier              = "db-f1-micro"
    edition           = "ENTERPRISE"
    availability_type = "ZONAL"
  }
}

resource "google_sql_database_instance" "billing" {
  name                = "billing"
  database_version    = "MYSQL_8_0_41"
  deletion_protection = false
  settings {
    tier              = "db-custom-2-7680"
    edition           = "ENTERPRISE"
    availability_type = "ZONAL"
  }
}

resource "google_sql_database_instance" "mail" {
  name                = "mail"
  database_version    = "POSTGRES_14"
  deletion_protection = false
  settings {
    tier              = "db-custom-1-3840"
    edition           = "ENTERPRISE"
    availability_type = "ZONAL"
  }
}
