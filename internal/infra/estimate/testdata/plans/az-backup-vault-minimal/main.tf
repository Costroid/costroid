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

resource "azurerm_data_protection_backup_instance_blob_storage" "main" {
  name     = "example-main"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplemain"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/blobs"
  storage_account_container_names = ["documents"]
}

resource "azurerm_data_protection_backup_instance_data_lake_storage" "main" {
  name     = "example-main"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplelakemain"
  backup_policy_data_lake_storage_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/lakes"
  storage_container_names = ["raw"]
}

resource "azurerm_data_protection_backup_instance_postgresql_flexible_server" "main" {
  name     = "example-main"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  server_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DBforPostgreSQL/flexibleServers/main"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/servers"
}

resource "azurerm_data_protection_backup_instance_cosmosdb_account" "main" {
  name     = "example-main"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.main.id
  cosmosdb_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DocumentDB/databaseAccounts/main"
  data_protection_backup_policy_cosmosdb_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/accounts"
}

resource "azurerm_data_protection_backup_instance_disk" "main" {
  name     = "example-main"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  disk_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/disks/main"
  snapshot_resource_group_name = azurerm_resource_group.main.name
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/disks"
}

resource "azurerm_data_protection_backup_instance_kubernetes_cluster" "main" {
  name     = "example-main"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  kubernetes_cluster_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.ContainerService/managedClusters/main"
  snapshot_resource_group_name = azurerm_resource_group.main.name
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/clusters"

  backup_datasource_parameters {
    included_namespaces = ["shop", "billing"]
  }
}

resource "azurerm_snapshot" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  create_option       = "Copy"
  source_uri          = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/disks/data"
}
