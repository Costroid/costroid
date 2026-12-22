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

resource "azurerm_storage_account" "plain" {
  name                     = "exampleplain"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

resource "azurerm_storage_account" "zones" {
  name                     = "examplezones"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "ZRS"
  access_tier              = "Cool"
}

# The key of the account encrypts its tables.
resource "azurerm_storage_account" "keyed" {
  name                      = "examplekeyed"
  resource_group_name       = azurerm_resource_group.main.name
  location                  = azurerm_resource_group.main.location
  account_tier              = "Standard"
  account_replication_type  = "GZRS"
  table_encryption_key_type = "Account"
  account_kind              = "StorageV2"
}

resource "azurerm_storage_account" "reads" {
  name                     = "examplereads"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "RAGZRS"
}

# A general purpose v1 account.
resource "azurerm_storage_account" "older" {
  name                     = "exampleolder"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "RAGRS"
  account_kind             = "Storage"
}

resource "azurerm_storage_account" "colder" {
  name                     = "examplecolder"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
  access_tier              = "Cold"
}

resource "azurerm_storage_table" "plain" {
  name               = "plain"
  storage_account_id = azurerm_storage_account.plain.id
}

resource "azurerm_storage_table" "zones" {
  name               = "zones"
  storage_account_id = azurerm_storage_account.zones.id
}

resource "azurerm_storage_table" "keyed" {
  name               = "keyed"
  storage_account_id = azurerm_storage_account.keyed.id
}

resource "azurerm_storage_table" "reads" {
  name               = "reads"
  storage_account_id = azurerm_storage_account.reads.id
}

resource "azurerm_storage_table" "older" {
  name               = "older"
  storage_account_id = azurerm_storage_account.older.id
}

# No usage stated.
resource "azurerm_storage_table" "silent" {
  name               = "silent"
  storage_account_id = azurerm_storage_account.plain.id
}

resource "azurerm_storage_queue" "plain" {
  name               = "plain"
  storage_account_id = azurerm_storage_account.plain.id
}

resource "azurerm_storage_queue" "zones" {
  name               = "zones"
  storage_account_id = azurerm_storage_account.zones.id
}

resource "azurerm_storage_queue" "reads" {
  name               = "reads"
  storage_account_id = azurerm_storage_account.reads.id
}

resource "azurerm_storage_queue" "older" {
  name               = "older"
  storage_account_id = azurerm_storage_account.older.id
}

# No usage stated.
resource "azurerm_storage_queue" "silent" {
  name               = "silent"
  storage_account_id = azurerm_storage_account.plain.id
}

resource "azurerm_storage_encryption_scope" "plain" {
  name               = "plain"
  storage_account_id = azurerm_storage_account.plain.id
  source             = "Microsoft.Storage"
}

resource "azurerm_storage_encryption_scope" "zones" {
  name               = "zones"
  storage_account_id = azurerm_storage_account.zones.id
  source             = "Microsoft.Storage"
}

resource "azurerm_storage_encryption_scope" "colder" {
  name               = "colder"
  storage_account_id = azurerm_storage_account.colder.id
  source             = "Microsoft.Storage"
}
