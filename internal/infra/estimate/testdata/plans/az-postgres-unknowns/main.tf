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

# High availability: the standby's price is named and not counted.
resource "azurerm_postgresql_flexible_server" "ha" {
  name                         = "ha-db"
  location                     = azurerm_resource_group.main.location
  resource_group_name          = azurerm_resource_group.main.name
  version                      = "16"
  sku_name                     = "GP_Standard_D2ds_v5"
  storage_mb                   = 65536
  storage_tier                 = "P30"
  geo_redundant_backup_enabled = true
  administrator_login          = "ops"
  administrator_password       = "Invented-Password-1"
  zone                         = "1"

  high_availability {
    mode                      = "ZoneRedundant"
    standby_availability_zone = "2"
  }
}

# A series priced per vCore only, on an elastic cluster of three nodes.
resource "azurerm_postgresql_flexible_server" "v6" {
  name                   = "v6-db"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  version                = "17"
  sku_name               = "GP_Standard_D4s_v6"
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"

  cluster {
    size = 3
  }
}
