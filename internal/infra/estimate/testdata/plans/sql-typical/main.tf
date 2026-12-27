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
  database_version    = "MYSQL_8_0"
  deletion_protection = false
  settings {
    tier              = "db-custom-4-16384"
    edition           = "ENTERPRISE"
    availability_type = "REGIONAL"
    disk_type         = "PD_SSD"
    disk_size         = 100
    backup_configuration {
      enabled            = true
      binary_log_enabled = true
    }
  }
}

resource "google_sql_database_instance" "reports" {
  name                = "reports"
  database_version    = "POSTGRES_15"
  deletion_protection = false
  settings {
    tier      = "db-g1-small"
    edition   = "ENTERPRISE"
    disk_type = "PD_HDD"
    disk_size = 50
  }
}

# A stopped instance is charged for its storage, not for its machine.
resource "google_sql_database_instance" "stopped" {
  name                = "stopped"
  database_version    = "POSTGRES_15"
  deletion_protection = false
  settings {
    tier              = "db-custom-2-7680"
    edition           = "ENTERPRISE"
    activation_policy = "NEVER"
    disk_size         = 100
  }
}

# Hyperdisk Balanced has prices of its own, and is the only disk of an N4.
resource "google_sql_database_instance" "hyperdisk" {
  name                = "hyperdisk"
  database_version    = "POSTGRES_17"
  deletion_protection = false
  settings {
    tier                       = "db-custom-N4-2-8192"
    edition                    = "ENTERPRISE"
    disk_type                  = "HYPERDISK_BALANCED"
    disk_size                  = 100
    data_disk_provisioned_iops = 6000
  }
}
