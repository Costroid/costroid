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

resource "azurerm_postgresql_flexible_server" "orders" {
  name                   = "orders-db"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  version                = "16"
  sku_name               = "GP_Standard_D4ds_v5"
  storage_mb             = 131072
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
}

resource "azurerm_postgresql_flexible_server" "analytics" {
  name                   = "analytics-db"
  location               = "North Europe"
  resource_group_name    = azurerm_resource_group.main.name
  version                = "16"
  sku_name               = "MO_Standard_E4ds_v5"
  storage_mb             = 262144
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
}

resource "azurerm_postgresql_flexible_server" "burst" {
  name                   = "burst-db"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  version                = "16"
  sku_name               = "B_Standard_B2ms"
  storage_mb             = 65536
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
}
