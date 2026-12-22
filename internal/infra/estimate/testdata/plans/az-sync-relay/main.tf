terraform {
  required_providers {
    azurerm = { source = "hashicorp/azurerm", version = "5.16.0" }
  }
}

# No Azure account: the provider takes an unsigned token from
# scripts/infra-token, and the plan reads nothing from Azure.
provider "azurerm" {
  features {}
  subscription_id                 = "00000000-0000-0000-0000-000000000000"
  tenant_id                       = "00000000-0000-0000-0000-000000000000"
  use_msi                         = true
  msi_endpoint                    = "http://127.0.0.1:8799/metadata/identity/oauth2/token"
  resource_provider_registrations = "none"
}

resource "azurerm_resource_group" "main" {
  name     = "example"
  location = "West Europe"
}

# A value the plan does not know until apply.
resource "terraform_data" "later" {
  input = "x"
}

resource "azurerm_virtual_network" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
  address_space       = ["10.0.0.0/16"]
}

resource "azurerm_subnet" "main" {
  resource_group_name  = azurerm_resource_group.main.name
  name                 = "example"
  virtual_network_name = azurerm_virtual_network.main.name
  address_prefixes     = ["10.0.0.0/24"]
}

resource "azurerm_mssql_server" "main" {
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  name                         = "example"
  version                      = "12.0"
  administrator_login          = "example"
  administrator_login_password = "Example-Password-1"
}

resource "azurerm_mssql_database" "main" {
  name      = "jobs"
  server_id = azurerm_mssql_server.main.id
  sku_name  = "S1"
}

# States no size, and has the smallest.
resource "azurerm_mssql_job_agent" "main" {
  name        = "example-main"
  location    = azurerm_resource_group.main.location
  database_id = azurerm_mssql_database.main.id
}

resource "azurerm_mssql_job_agent" "large" {
  name        = "example-large"
  location    = azurerm_resource_group.main.location
  database_id = azurerm_mssql_database.main.id
  sku         = "JA400"
}

resource "azurerm_mssql_job_agent" "sku_later" {
  name        = "example-sku_later"
  location    = azurerm_resource_group.main.location
  database_id = azurerm_mssql_database.main.id
  sku         = terraform_data.later.output
}

resource "azurerm_active_directory_domain_service" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-main"
  domain_name         = "main.example.com"
  sku                 = "Enterprise"

  initial_replica_set {
    subnet_id = azurerm_subnet.main.id
  }
}

resource "azurerm_active_directory_domain_service_replica_set" "second" {
  domain_service_id = azurerm_active_directory_domain_service.main.id
  location          = azurerm_resource_group.main.location
  subnet_id         = azurerm_subnet.main.id
}

# Trusts the accounts of a domain elsewhere.
resource "azurerm_active_directory_domain_service" "resource" {
  resource_group_name       = azurerm_resource_group.main.name
  location                  = azurerm_resource_group.main.location
  name                      = "example-resource"
  domain_name               = "resource.example.com"
  sku                       = "Premium"
  domain_configuration_type = "ResourceTrusting"

  initial_replica_set {
    subnet_id = azurerm_subnet.main.id
  }
}

resource "azurerm_active_directory_domain_service_replica_set" "resource" {
  domain_service_id = azurerm_active_directory_domain_service.resource.id
  location          = azurerm_resource_group.main.location
  subnet_id         = azurerm_subnet.main.id
}

resource "azurerm_active_directory_domain_service" "synced" {
  resource_group_name       = azurerm_resource_group.main.name
  location                  = azurerm_resource_group.main.location
  name                      = "example-synced"
  domain_name               = "synced.example.com"
  sku                       = "Standard"
  domain_configuration_type = "FullySynced"

  initial_replica_set {
    subnet_id = azurerm_subnet.main.id
  }
}

resource "azurerm_active_directory_domain_service" "kind_later" {
  resource_group_name       = azurerm_resource_group.main.name
  location                  = azurerm_resource_group.main.location
  name                      = "example-kind-later"
  domain_name               = "kind-later.example.com"
  sku                       = "Enterprise"
  domain_configuration_type = terraform_data.later.output

  initial_replica_set {
    subnet_id = azurerm_subnet.main.id
  }
}

resource "azurerm_managed_lustre_file_system" "main" {
  resource_group_name    = azurerm_resource_group.main.name
  location               = azurerm_resource_group.main.location
  name                   = "example-main"
  sku_name               = "AMLFS-Durable-Premium-250"
  subnet_id              = azurerm_subnet.main.id
  storage_capacity_in_tb = 8
  zones                  = ["1"]

  maintenance_window {
    day_of_week        = "Friday"
    time_of_day_in_utc = "22:00"
  }
}

resource "azurerm_managed_lustre_file_system" "fills" {
  resource_group_name    = azurerm_resource_group.main.name
  location               = azurerm_resource_group.main.location
  name                   = "example-fills"
  sku_name               = "AMLFS-Durable-Premium-125"
  subnet_id              = azurerm_subnet.main.id
  storage_capacity_in_tb = 16
  zones                  = ["1"]

  maintenance_window {
    day_of_week        = "Friday"
    time_of_day_in_utc = "22:00"
  }

  hsm_setting {
    container_id         = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/example/blobServices/default/containers/data"
    logging_container_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/example/blobServices/default/containers/logs"
  }
}

# States no size, and commits to 100 GB a day.
resource "azurerm_log_analytics_cluster" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-main"

  identity {
    type = "SystemAssigned"
  }
}

resource "azurerm_log_analytics_cluster" "large" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-large"
  size_gb             = 500

  identity {
    type = "SystemAssigned"
  }
}

# Sends its data to a cluster, which is charged for it.
resource "azurerm_log_analytics_workspace" "linked" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
  sku                 = "LACluster"
}

resource "azurerm_relay_namespace" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
  sku_name            = "Standard"
}

resource "azurerm_relay_namespace" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-quiet"
  sku_name            = "Standard"
}

resource "azurerm_relay_hybrid_connection" "main" {
  resource_group_name  = azurerm_resource_group.main.name
  name                 = "example-main"
  relay_namespace_name = azurerm_relay_namespace.main.name
}

resource "azurerm_relay_hybrid_connection" "quiet" {
  resource_group_name  = azurerm_resource_group.main.name
  name                 = "example-quiet"
  relay_namespace_name = azurerm_relay_namespace.main.name
}

resource "azurerm_storage_sync" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
}

resource "azurerm_storage_sync" "one" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-one"
}

resource "azurerm_storage_sync" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-quiet"
}

resource "azurerm_storage_account" "main" {
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  name                     = "examplemain"
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

resource "azurerm_storage_account" "lake" {
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  name                     = "examplelake"
  account_tier             = "Standard"
  account_replication_type = "ZRS"
  access_tier              = "Cool"
  is_hns_enabled           = true
}

resource "azurerm_storage_account" "blocks" {
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  name                     = "exampleblocks"
  account_tier             = "Premium"
  account_replication_type = "LRS"
  account_kind             = "BlockBlobStorage"
}

resource "azurerm_storage_account" "fast_lake" {
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  name                     = "examplefastlake"
  account_tier             = "Premium"
  account_replication_type = "ZRS"
  account_kind             = "BlockBlobStorage"
  is_hns_enabled           = true
}

resource "azurerm_storage_account" "older" {
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  name                     = "exampleolder"
  account_tier             = "Standard"
  account_replication_type = "LRS"
  account_kind             = "BlobStorage"
}

resource "azurerm_storage_blob_inventory_policy" "main" {
  storage_account_id = azurerm_storage_account.main.id

  rules {
    name                   = "all"
    storage_container_name = "inventory"
    format                 = "Csv"
    schedule               = "Daily"
    scope                  = "Container"
    schema_fields          = ["Name", "Last-Modified"]
  }
}

resource "azurerm_storage_blob_inventory_policy" "lake" {
  storage_account_id = azurerm_storage_account.lake.id

  rules {
    name                   = "all"
    storage_container_name = "inventory"
    format                 = "Csv"
    schedule               = "Daily"
    scope                  = "Container"
    schema_fields          = ["Name", "Last-Modified"]
  }
}

resource "azurerm_storage_blob_inventory_policy" "blocks" {
  storage_account_id = azurerm_storage_account.blocks.id

  rules {
    name                   = "all"
    storage_container_name = "inventory"
    format                 = "Csv"
    schedule               = "Daily"
    scope                  = "Container"
    schema_fields          = ["Name", "Last-Modified"]
  }
}

resource "azurerm_storage_blob_inventory_policy" "fast_lake" {
  storage_account_id = azurerm_storage_account.fast_lake.id

  rules {
    name                   = "all"
    storage_container_name = "inventory"
    format                 = "Csv"
    schedule               = "Daily"
    scope                  = "Container"
    schema_fields          = ["Name", "Last-Modified"]
  }
}

resource "azurerm_storage_blob_inventory_policy" "older" {
  storage_account_id = azurerm_storage_account.older.id

  rules {
    name                   = "all"
    storage_container_name = "inventory"
    format                 = "Csv"
    schedule               = "Daily"
    scope                  = "Container"
    schema_fields          = ["Name", "Last-Modified"]
  }
}

resource "azurerm_storage_account" "names_later" {
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  name                     = "examplenameslater"
  account_tier             = "Premium"
  account_replication_type = "LRS"
  account_kind             = "BlockBlobStorage"
  is_hns_enabled           = terraform_data.later.output == "x"
}

resource "azurerm_storage_blob_inventory_policy" "names_later" {
  storage_account_id = azurerm_storage_account.names_later.id

  rules {
    name                   = "all"
    storage_container_name = "inventory"
    format                 = "Csv"
    schedule               = "Daily"
    scope                  = "Container"
    schema_fields          = ["Name", "Last-Modified"]
  }
}

resource "azurerm_storage_account" "second" {
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  name                     = "examplesecond"
  account_tier             = "Standard"
  account_replication_type = "RAGRS"
}

resource "azurerm_storage_blob_inventory_policy" "quiet" {
  storage_account_id = azurerm_storage_account.second.id

  rules {
    name                   = "all"
    storage_container_name = "inventory"
    format                 = "Csv"
    schedule               = "Daily"
    scope                  = "Container"
    schema_fields          = ["Name", "Last-Modified"]
  }
}
