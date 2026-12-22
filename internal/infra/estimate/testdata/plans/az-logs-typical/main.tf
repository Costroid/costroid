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

# States no tier, which is the pay-as-you-go one.
resource "azurerm_log_analytics_workspace" "app" {
  name                = "example-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  retention_in_days   = 90
}

# A commitment of 200 GB a day.
resource "azurerm_log_analytics_workspace" "central" {
  name                               = "example-central"
  resource_group_name                = azurerm_resource_group.main.name
  location                           = azurerm_resource_group.main.location
  sku                                = "CapacityReservation"
  reservation_capacity_in_gb_per_day = 200
  retention_in_days                  = 180
}

# One table keeps its data for longer than the workspace does.
resource "azurerm_log_analytics_workspace" "tables" {
  name                = "example-tables"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "PerGB2018"
}
