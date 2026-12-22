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

resource "azurerm_managed_redis" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku_name            = "Balanced_B10"

  default_database {}
}

resource "azurerm_managed_redis" "test" {
  name                      = "example-test"
  resource_group_name       = azurerm_resource_group.main.name
  location                  = azurerm_resource_group.main.location
  sku_name                  = "Balanced_B10"
  high_availability_enabled = false

  default_database {}
}

resource "azurerm_managed_redis" "large" {
  name                = "example-large"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku_name            = "MemoryOptimized_M20"

  default_database {}
}

resource "azurerm_managed_redis" "fast" {
  name                = "example-fast"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku_name            = "ComputeOptimized_X5"

  default_database {}
}

resource "azurerm_managed_redis" "flash" {
  name                = "example-flash"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku_name            = "FlashOptimized_A250"

  default_database {}
}

# Its region sells no such size in the prices the estimate read.
resource "azurerm_managed_redis" "north" {
  name                = "example-north"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  sku_name            = "Balanced_B1000"

  default_database {}
}
