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

resource "azurerm_mssql_server" "main" {
  name                         = "costroid-sql"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  version                      = "12.0"
  administrator_login          = "ops"
  administrator_login_password = "Invented-Password-1"
}

resource "azurerm_resource_group" "later" {
  name     = "later"
  location = "westeurope"
}

# Serverless with auto-pause on and no usage: the compute is left out with
# its price.
resource "azurerm_mssql_database" "dev" {
  name                        = "dev"
  server_id                   = azurerm_mssql_server.main.id
  sku_name                    = "GP_S_Gen5_1"
  min_capacity                = 1
  auto_pause_delay_in_minutes = 60
  max_size_gb                 = 32
}

# No sku_name: Azure picks one, which the plan does not know.
resource "azurerm_mssql_database" "default" {
  name      = "default"
  server_id = azurerm_mssql_server.main.id
}

# The pool's id is not known until apply: the database is in a pool.
resource "azurerm_mssql_database" "pooled" {
  name            = "pooled"
  server_id       = azurerm_mssql_server.main.id
  elastic_pool_id = "${azurerm_resource_group.later.id}/providers/Microsoft.Sql/servers/costroid-sql/elasticPools/later"
}

# Premium-series hardware is not priced yet.
resource "azurerm_mssql_database" "premium_series" {
  name      = "premium-series"
  server_id = azurerm_mssql_server.main.id
  sku_name  = "HS_PRMS_2"
}

# A database on a server made elsewhere: its location is not known.
resource "azurerm_mssql_database" "elsewhere" {
  name      = "elsewhere"
  server_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Sql/servers/elsewhere"
  sku_name  = "Basic"
}

# A data warehouse, which is no database the prices of vCores and DTUs hold.
resource "azurerm_mssql_database" "warehouse" {
  name      = "warehouse"
  server_id = azurerm_mssql_server.main.id
  sku_name  = "DW100c"
}
