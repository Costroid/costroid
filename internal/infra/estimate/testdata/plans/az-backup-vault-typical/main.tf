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

resource "azurerm_data_protection_backup_vault" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  datastore_type      = "VaultStore"
  redundancy          = "GeoRedundant"
}

resource "azurerm_data_protection_backup_policy_blob_storage" "main" {
  name                                   = "local"
  vault_id                               = azurerm_data_protection_backup_vault.main.id
  operational_default_retention_duration = "P30D"
}

resource "azurerm_data_protection_backup_instance_blob_storage" "local" {
  name     = "example-local"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplelocal"
  backup_policy_id = azurerm_data_protection_backup_policy_blob_storage.main.id
}

resource "azurerm_data_protection_backup_instance_blob_storage" "step_a" {
  name     = "example-step-a"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplestepa"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/blobs"
  storage_account_container_names = ["documents"]
}

resource "azurerm_data_protection_backup_instance_blob_storage" "step_b" {
  name     = "example-step-b"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplestepb"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/blobs"
  storage_account_container_names = ["documents"]
}

resource "azurerm_data_protection_backup_instance_blob_storage" "step_c" {
  name     = "example-step-c"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplestepc"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/blobs"
  storage_account_container_names = ["documents"]
}

resource "azurerm_data_protection_backup_instance_blob_storage" "step_d" {
  name     = "example-step-d"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplestepd"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/blobs"
  storage_account_container_names = ["documents"]
}

resource "azurerm_data_protection_backup_instance_blob_storage" "full" {
  name     = "example-full"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplefull"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/blobs"
  storage_account_container_names = ["documents"]
}

resource "azurerm_data_protection_backup_instance_data_lake_storage" "raw" {
  name     = "example-raw"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplelakeraw"
  backup_policy_data_lake_storage_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/lakes"
  storage_container_names = ["raw"]
}

resource "azurerm_data_protection_backup_instance_data_lake_storage" "step_a" {
  name     = "example-step-a"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplelakestep_a"
  backup_policy_data_lake_storage_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/lakes"
  storage_container_names = ["raw"]
}

resource "azurerm_data_protection_backup_instance_data_lake_storage" "step_b" {
  name     = "example-step-b"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplelakestep_b"
  backup_policy_data_lake_storage_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/lakes"
  storage_container_names = ["raw"]
}

resource "azurerm_data_protection_backup_instance_data_lake_storage" "step_c" {
  name     = "example-step-c"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplelakestep_c"
  backup_policy_data_lake_storage_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/lakes"
  storage_container_names = ["raw"]
}

resource "azurerm_data_protection_backup_instance_data_lake_storage" "step_d" {
  name     = "example-step-d"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplelakestep_d"
  backup_policy_data_lake_storage_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/lakes"
  storage_container_names = ["raw"]
}

resource "azurerm_data_protection_backup_instance_postgresql_flexible_server" "orders" {
  name     = "example-orders"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  server_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DBforPostgreSQL/flexibleServers/orders"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/servers"
}

resource "azurerm_data_protection_backup_instance_postgresql_flexible_server" "ledger" {
  name     = "example-ledger"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  server_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DBforPostgreSQL/flexibleServers/ledger"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/servers"
}

resource "azurerm_data_protection_backup_instance_cosmosdb_account" "carts" {
  name     = "example-carts"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.main.id
  cosmosdb_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DocumentDB/databaseAccounts/carts"
  data_protection_backup_policy_cosmosdb_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/accounts"
}

resource "azurerm_data_protection_backup_instance_cosmosdb_account" "events" {
  name     = "example-events"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.main.id
  cosmosdb_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DocumentDB/databaseAccounts/events"
  data_protection_backup_policy_cosmosdb_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/accounts"
}

resource "azurerm_data_protection_backup_instance_disk" "data" {
  name     = "example-data"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  disk_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/disks/data"
  snapshot_resource_group_name = azurerm_resource_group.main.name
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/disks"
}

resource "azurerm_data_protection_backup_instance_kubernetes_cluster" "shop" {
  name     = "example-shop"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  kubernetes_cluster_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.ContainerService/managedClusters/shop"
  snapshot_resource_group_name = azurerm_resource_group.main.name
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/clusters"

  backup_datasource_parameters {
    included_namespaces = ["shop", "billing"]
  }
}

resource "azurerm_data_protection_backup_vault" "one" {
  name                = "example-one"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  datastore_type      = "VaultStore"
  redundancy          = "LocallyRedundant"
}

resource "azurerm_data_protection_backup_instance_blob_storage" "one" {
  name     = "example-one"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.one.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/exampleone"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/blobs"
  storage_account_container_names = ["documents"]
}

resource "azurerm_data_protection_backup_vault" "zones" {
  name                = "example-zones"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  datastore_type      = "VaultStore"
  redundancy          = "ZoneRedundant"
}

resource "azurerm_data_protection_backup_instance_data_lake_storage" "zones" {
  name     = "example-zones"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.zones.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplelakezones"
  backup_policy_data_lake_storage_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/lakes"
  storage_container_names = ["raw"]
}

resource "azurerm_data_protection_backup_vault" "across" {
  name                = "example-across"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  datastore_type      = "VaultStore"
  redundancy          = "GeoRedundant"
  cross_region_restore_enabled = true
}

resource "azurerm_data_protection_backup_instance_postgresql_flexible_server" "across" {
  name     = "example-across"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.across.id
  server_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DBforPostgreSQL/flexibleServers/across"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/servers"
}

resource "azurerm_snapshot" "data" {
  name                = "example-data"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  create_option       = "Copy"
  source_uri          = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/disks/data"
  incremental_enabled = true
}
