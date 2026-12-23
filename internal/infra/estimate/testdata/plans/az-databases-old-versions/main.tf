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
  version                = "12"
  sku_name               = "GP_Standard_D4ds_v5"
  storage_mb             = 32768
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
}

resource "azurerm_postgresql_flexible_server" "stock" {
  name                   = "stock-db"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  version                = "13"
  sku_name               = "GP_Standard_D2ds_v5"
  storage_mb             = 32768
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
  high_availability {
    mode                      = "ZoneRedundant"
    standby_availability_zone = "2"
  }
}

resource "azurerm_postgresql_flexible_server" "ledger" {
  name                   = "ledger-db"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  version                = "11"
  sku_name               = "B_Standard_B1ms"
  storage_mb             = 32768
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
}

resource "azurerm_postgresql_flexible_server" "mail" {
  name                   = "mail-db"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  version                = "14"
  sku_name               = "B_Standard_B2ms"
  storage_mb             = 32768
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
}

resource "azurerm_postgresql_flexible_server" "restored" {
  name                              = "restored-db"
  location                          = azurerm_resource_group.main.location
  resource_group_name               = azurerm_resource_group.main.name
  create_mode                       = "PointInTimeRestore"
  source_server_id                  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DBforPostgreSQL/flexibleServers/orders"
  point_in_time_restore_time_in_utc = "2026-12-01T00:00:00Z"
  sku_name                          = "B_Standard_B1ms"
  storage_mb                        = 32768
  administrator_login               = "ops"
  administrator_password            = "Invented-Password-1"
  zone                              = "1"
}

resource "azurerm_mysql_flexible_server" "shop" {
  name                   = "shop-db"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  version                = "5.7"
  sku_name               = "GP_Standard_D16ds_v4"
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
  storage {
    size_gb = 20
  }
  high_availability {
    mode                      = "ZoneRedundant"
    standby_availability_zone = "2"
  }
}

resource "azurerm_mysql_flexible_server" "wiki" {
  name                   = "wiki-db"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  version                = "5.7"
  sku_name               = "B_Standard_B2ms"
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
  storage {
    size_gb = 20
  }
}

resource "azurerm_mysql_flexible_server" "billing" {
  name                   = "billing-db"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  version                = "8.0.21"
  sku_name               = "B_Standard_B1ms"
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
  storage {
    size_gb = 20
  }
}

resource "azurerm_mysql_flexible_server" "unstated" {
  name                   = "unstated-db"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  sku_name               = "B_Standard_B1ms"
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"
  storage {
    size_gb = 20
  }
}
