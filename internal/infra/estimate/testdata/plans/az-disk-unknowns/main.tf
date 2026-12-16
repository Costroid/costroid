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

resource "azurerm_managed_disk" "source" {
  name                 = "source"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = 64
}

# A copy states no size: Azure takes the source's at apply.
resource "azurerm_managed_disk" "copy" {
  name                 = "copy"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "Premium_LRS"
  create_option        = "Copy"
  source_resource_id   = azurerm_managed_disk.source.id
}

# Transactions with no usage: the price is named, and nothing is priced.
resource "azurerm_managed_disk" "scratch" {
  name                 = "scratch"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "Standard_LRS"
  create_option        = "Empty"
  disk_size_gb         = 32
}

# The location is the resource group's, known only at apply.
resource "azurerm_resource_group" "later" {
  name     = "later-${azurerm_managed_disk.source.id}"
  location = "westeurope"
}

resource "azurerm_managed_disk" "elsewhere" {
  name                 = "elsewhere"
  location             = "${azurerm_resource_group.main.location}${substr(azurerm_resource_group.later.id, 0, 0)}"
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "StandardSSD_LRS"
  create_option        = "Empty"
  disk_size_gb         = 64
}

# Premium SSD v2 that leaves its performance to Azure.
resource "azurerm_managed_disk" "defaults" {
  name                 = "defaults"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "PremiumV2_LRS"
  create_option        = "Empty"
  disk_size_gb         = 100
  zone                 = "2"
}
