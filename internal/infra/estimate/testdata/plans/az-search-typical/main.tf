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

resource "azurerm_search_service" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "standard"
  replica_count       = 3
  partition_count     = 2
  semantic_search_sku = "standard"
}

resource "azurerm_search_service" "large" {
  name                = "example-large"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "standard2"
  semantic_search_sku = "standard"
}

resource "azurerm_search_service" "dense" {
  name                = "example-dense"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "standard3"
  hosting_mode        = "HighDensity"
  partition_count     = 3
}

resource "azurerm_search_service" "archive" {
  name                = "example-archive"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "storage_optimized_l1"
  replica_count       = 2
}

resource "azurerm_search_service" "deep" {
  name                = "example-deep"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "storage_optimized_l2"
}

resource "azurerm_search_service" "north" {
  name                = "example-north"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  sku                 = "basic"
  replica_count       = 2
}

resource "azurerm_search_service" "trial" {
  name                = "example-trial"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "free"
}
