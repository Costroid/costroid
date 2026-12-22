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

resource "azurerm_virtual_network" "seed" {
  name                = "seed"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  address_space       = ["10.0.0.0/16"]
}

# The tier is known after apply.
resource "azurerm_log_analytics_workspace" "later" {
  name                = "example-later"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = length(azurerm_virtual_network.seed.id) > 0 ? "PerGB2018" : "Standalone"
}

# A tier Azure keeps for older subscriptions.
resource "azurerm_log_analytics_workspace" "old" {
  name                = "example-old"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "PerNode"
}

# The retention is known after apply.
resource "azurerm_log_analytics_workspace" "kept" {
  name                = "example-kept"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "PerGB2018"
  retention_in_days   = length(azurerm_virtual_network.seed.id) > 0 ? 365 : 30
}

# The price of the data includes 31 days.
resource "azurerm_log_analytics_workspace" "month" {
  name                = "example-month"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "PerGB2018"
  retention_in_days   = 31
}

# 29 days more than the price of the data includes.
resource "azurerm_log_analytics_workspace" "quarter" {
  name                = "example-quarter"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "PerGB2018"
  retention_in_days   = 60
}

# The price list states no price for a commitment of 50 GB.
resource "azurerm_log_analytics_workspace" "small" {
  name                               = "example-small"
  resource_group_name                = azurerm_resource_group.main.name
  location                           = azurerm_resource_group.main.location
  sku                                = "CapacityReservation"
  reservation_capacity_in_gb_per_day = 50
}

# Linked to a cluster.
resource "azurerm_log_analytics_workspace" "linked" {
  name                = "example-linked"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "LACluster"
}
