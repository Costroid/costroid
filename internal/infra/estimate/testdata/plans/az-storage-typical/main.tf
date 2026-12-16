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

# A Cool account, geo-redundant: data read from it is billed, and data
# replicated to the secondary region is named.
resource "azurerm_storage_account" "archive" {
  name                     = "costroidarchive"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "GRS"
  access_tier              = "Cool"
}

# A Hot account past 50 TB: its capacity is priced band by band.
resource "azurerm_storage_account" "lake" {
  name                     = "costroidlake"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "ZRS"
  access_tier              = "Hot"
  is_hns_enabled           = true
}

resource "azurerm_storage_account" "media" {
  name                     = "costroidmedia"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "RAGRS"
  access_tier              = "Hot"
}

resource "azurerm_storage_account" "fast" {
  name                     = "costroidfast"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Premium"
  account_kind             = "BlockBlobStorage"
  account_replication_type = "ZRS"
}

resource "azurerm_storage_account" "files" {
  name                     = "costroidfiles"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Premium"
  account_kind             = "FileStorage"
  account_replication_type = "LRS"
}

# A transaction optimized share pays for what it holds and its
# transactions; a Premium share for its quota.
resource "azurerm_storage_share" "team" {
  name               = "team"
  storage_account_id = azurerm_storage_account.media.id
  quota              = 100
  access_tier        = "TransactionOptimized"
}

resource "azurerm_storage_share" "builds" {
  name               = "builds"
  storage_account_id = azurerm_storage_account.files.id
  quota              = 256
}

resource "azurerm_storage_container" "media" {
  name               = "media"
  storage_account_id = azurerm_storage_account.media.id
}
