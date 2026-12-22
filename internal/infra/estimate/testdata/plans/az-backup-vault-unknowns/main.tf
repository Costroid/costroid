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

resource "terraform_data" "later" {
}

resource "azurerm_data_protection_backup_vault" "kind" {
  name                = "example-kind"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  datastore_type      = "VaultStore"
  redundancy          = terraform_data.later.id
}

resource "azurerm_data_protection_backup_instance_blob_storage" "kind" {
  name     = "example-kind"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.kind.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplekind"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/blobs"
  storage_account_container_names = ["documents"]
}

resource "azurerm_data_protection_backup_instance_postgresql_flexible_server" "kind" {
  name     = "example-kind"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.kind.id
  server_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DBforPostgreSQL/flexibleServers/kind"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/servers"
}

resource "azurerm_data_protection_backup_vault" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  datastore_type      = "VaultStore"
  redundancy          = "GeoRedundant"
}

resource "azurerm_data_protection_backup_instance_blob_storage" "names" {
  name     = "example-names"
  location = azurerm_resource_group.main.location
  vault_id = azurerm_data_protection_backup_vault.main.id
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplenames"
  backup_policy_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/blobs"
  storage_account_container_names = terraform_data.later.id == "" ? [] : ["documents"]
}

resource "azurerm_data_protection_backup_vault" "place" {
  name                = "example-place"
  resource_group_name = azurerm_resource_group.main.name
  location            = terraform_data.later.id
  datastore_type      = "VaultStore"
  redundancy          = "GeoRedundant"
}

resource "azurerm_data_protection_backup_instance_cosmosdb_account" "place" {
  name     = "example-place"
  location = azurerm_resource_group.main.location
  data_protection_backup_vault_id = azurerm_data_protection_backup_vault.place.id
  cosmosdb_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DocumentDB/databaseAccounts/place"
  data_protection_backup_policy_cosmosdb_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataProtection/backupVaults/example/backupPolicies/accounts"
}
