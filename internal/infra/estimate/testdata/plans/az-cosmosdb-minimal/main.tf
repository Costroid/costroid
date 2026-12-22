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

resource "azurerm_cosmosdb_account" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  offer_type          = "Standard"
  consistency_policy {
    consistency_level = "Session"
  }
  geo_location {
    location          = azurerm_resource_group.main.location
    failover_priority = 0
  }
}

resource "azurerm_cosmosdb_sql_database" "shop" {
  name                = "shop"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.main.name
  throughput          = 400
}

resource "azurerm_cosmosdb_sql_container" "orders" {
  name                = "orders"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.main.name
  database_name       = azurerm_cosmosdb_sql_database.shop.name
  partition_key_paths = ["/id"]
}
