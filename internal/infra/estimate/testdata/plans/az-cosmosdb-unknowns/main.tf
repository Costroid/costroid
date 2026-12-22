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

# The second region is not known.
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
  geo_location {
    location          = length(azurerm_virtual_network.seed.id) > 0 ? "North Europe" : "Italy North"
    failover_priority = 1
  }
}

# Neither is the throughput.
resource "azurerm_cosmosdb_sql_database" "later" {
  name                = "later"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.main.name
  throughput          = length(azurerm_virtual_network.seed.id) > 0 ? 400 : 500
}

resource "azurerm_cosmosdb_sql_container" "fixed" {
  name                = "fixed"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.main.name
  database_name       = azurerm_cosmosdb_sql_database.later.name
  partition_key_paths = ["/id"]
  throughput          = 400
}

resource "azurerm_cosmosdb_sql_container" "scaled" {
  name                = "scaled"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.main.name
  database_name       = azurerm_cosmosdb_sql_database.later.name
  partition_key_paths = ["/id"]
  autoscale_settings {
    max_throughput = length(azurerm_virtual_network.seed.id) > 0 ? 4000 : 5000
  }
}

resource "azurerm_cosmosdb_account" "zones" {
  name                = "example-zones"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  offer_type          = "Standard"
  consistency_policy {
    consistency_level = "Session"
  }
  geo_location {
    location          = azurerm_resource_group.main.location
    failover_priority = 0
    zone_redundant    = length(azurerm_virtual_network.seed.id) > 0 ? true : false
  }
}

resource "azurerm_cosmosdb_table" "zoned" {
  name                = "zoned"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.zones.name
  throughput          = 400
}

# The account is not in the plan.
resource "azurerm_cosmosdb_sql_database" "elsewhere" {
  name                = "elsewhere"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = "example-elsewhere"
  throughput          = 400
}
