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

resource "google_bigquery_data_transfer_config" "nightly" {
  display_name           = "nightly"
  location               = "EU"
  data_source_id         = "scheduled_query"
  destination_dataset_id = "shop"
  params                 = {}
}

resource "google_bigquery_data_transfer_config" "files" {
  display_name           = "files"
  location               = "EU"
  data_source_id         = "google_cloud_storage"
  destination_dataset_id = "shop"
  params                 = {}
}

resource "google_bigquery_data_transfer_config" "sales" {
  display_name           = "sales"
  location               = "EU"
  data_source_id         = "salesforce"
  destination_dataset_id = "shop"
  params                 = {}
}

resource "google_bigquery_data_transfer_config" "later" {
  display_name           = "later"
  location               = "EU"
  data_source_id         = terraform_data.later.output
  destination_dataset_id = "shop"
  params                 = {}
}

resource "google_looker_instance" "main" {
  name             = "main"
  platform_edition = "LOOKER_CORE_STANDARD_ANNUAL"
  region           = "europe-west3"
  oauth_config {
    client_id     = "invented"
    client_secret = "invented"
  }
}

resource "google_dataplex_datascan" "orders" {
  location     = "europe-west3"
  data_scan_id = "orders"
  data {
    resource = "//bigquery.googleapis.com/projects/costroid-example/datasets/shop/tables/orders"
  }
  execution_spec {
    trigger {
      on_demand {}
    }
  }
  data_profile_spec {}
}

resource "google_os_config_patch_deployment" "weekly" {
  patch_deployment_id = "weekly"
  instance_filter {
    all = true
  }
  one_time_schedule {
    execute_time = "2999-10-10T10:10:10.045123456Z"
  }
}

resource "google_oracle_database_autonomous_database" "orders" {
  autonomous_database_id = "orders"
  location               = "europe-west3"
  database               = "orders"
  admin_password         = "invented-Passw0rd"
  network                = "projects/costroid-example/global/networks/main"
  cidr                   = "10.5.0.0/24"
  properties {
    compute_count        = "2"
    data_storage_size_tb = "1"
    db_version           = "19c"
    db_workload          = "OLTP"
    license_type         = "LICENSE_INCLUDED"
  }
}

resource "google_oracle_database_cloud_exadata_infrastructure" "orders" {
  cloud_exadata_infrastructure_id = "orders"
  location                        = "europe-west3"
  properties {
    shape = "Exadata.X11M"
  }
}

resource "google_oracle_database_cloud_vm_cluster" "orders" {
  cloud_vm_cluster_id    = "orders"
  location               = "europe-west3"
  exadata_infrastructure = google_oracle_database_cloud_exadata_infrastructure.orders.id
  properties {
    cpu_core_count = 8
    license_type   = "LICENSE_INCLUDED"
  }
}

resource "google_oracle_database_db_system" "orders" {
  db_system_id = "orders"
  location     = "europe-west3"
  display_name = "orders"
  odb_subnet   = "projects/costroid-example/locations/europe-west3/odbNetworks/main/odbSubnets/clients"
  properties {
    compute_count                = 4
    database_edition             = "ENTERPRISE_EDITION"
    initial_data_storage_size_gb = 256
    license_model                = "LICENSE_INCLUDED"
    shape                        = "VM.Standard.x86"
    ssh_public_keys              = ["ssh-rsa invented"]
  }
}

resource "google_oracle_database_exascale_db_storage_vault" "orders" {
  exascale_db_storage_vault_id = "orders"
  location                     = "europe-west3"
  display_name                 = "orders"
  properties {
    exascale_db_storage_details {
      total_size_gbs = 512
    }
  }
}

resource "google_oracle_database_exadb_vm_cluster" "orders" {
  exadb_vm_cluster_id = "orders"
  location            = "europe-west3"
  display_name        = "orders"
  odb_subnet          = "projects/costroid-example/locations/europe-west3/odbNetworks/main/odbSubnets/clients"
  backup_odb_subnet   = "projects/costroid-example/locations/europe-west3/odbNetworks/main/odbSubnets/backups"
  properties {
    enabled_ecpu_count_per_node = 8
    exascale_db_storage_vault   = google_oracle_database_exascale_db_storage_vault.orders.id
    grid_image_id               = "invented"
    hostname_prefix             = "orders"
    node_count                  = 2
    shape_attribute             = "SMART_STORAGE"
    ssh_public_keys             = ["ssh-rsa invented"]
    vm_file_system_storage {
      size_in_gbs_per_node = 220
    }
  }
}

resource "google_oracle_database_goldengate_deployment" "orders" {
  goldengate_deployment_id = "orders"
  location                 = "europe-west3"
  display_name             = "orders"
  odb_subnet               = "projects/costroid-example/locations/europe-west3/odbNetworks/main/odbSubnets/clients"
  properties {
    deployment_type = "DATABASE_ORACLE"
    ogg_data {
      admin_username = "invented"
      deployment     = "orders"
    }
  }
}

resource "google_os_config_os_policy_assignment" "agents" {
  name     = "agents"
  location = "europe-west3-a"
  instance_filter {
    all = true
  }
  os_policies {
    id   = "agents"
    mode = "ENFORCEMENT"
    resource_groups {
      resources {
        id = "curl"
        pkg {
          desired_state = "INSTALLED"
          apt {
            name = "curl"
          }
        }
      }
    }
  }
  rollout {
    disruption_budget {
      percent = 100
    }
    min_wait_duration = "3s"
  }
}
