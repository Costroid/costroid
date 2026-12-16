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

variable "replication" {
  type    = string
  default = "GRS"
}

resource "azurerm_resource_group" "later" {
  name     = "later"
  location = "northeurope"
}

# No usage file: each part is left out with its price. The account is in
# North Europe, and its tier is not set.
resource "azurerm_storage_account" "logs" {
  name                     = "costroidlogs"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = "North Europe"
  account_tier             = "Standard"
  account_replication_type = "LRS"
  sftp_enabled             = true
  is_hns_enabled           = true
}

# The redundancy is not known until apply.
resource "azurerm_storage_account" "later" {
  name                     = "costroidlater"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "${var.replication}${substr(azurerm_resource_group.later.id, 0, 0)}"
}

# A Cool account whose tier states no price of list operations.
resource "azurerm_storage_account" "cool" {
  name                     = "costroidcool"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
  access_tier              = "Cool"
}

# A general-purpose v1 account is not priced.
resource "azurerm_storage_account" "classic" {
  name                     = "costroidclassic"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_kind             = "Storage"
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

# A share of a Cool account, with no usage, and a share of an account made
# elsewhere.
resource "azurerm_storage_share" "cold" {
  name               = "cold"
  storage_account_id = azurerm_storage_account.cool.id
  quota              = 500
  access_tier        = "Cool"
}

resource "azurerm_storage_share" "elsewhere" {
  name               = "elsewhere"
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/elsewhere"
  quota              = 50
}

resource "azurerm_storage_container" "logs" {
  name               = "logs"
  storage_account_id = azurerm_storage_account.logs.id
}
