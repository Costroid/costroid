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

resource "azurerm_redis_cache" "scratch" {
  name                = "costroid-example-scratch"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  capacity            = 0
  family              = "C"
  sku_name            = "Basic"
}

resource "azurerm_redis_cache" "sessions" {
  name                = "costroid-example-sessions"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  capacity            = 2
  family              = "C"
  sku_name            = "Standard"
}

# Three shards of two nodes each.
resource "azurerm_redis_cache" "catalog" {
  name                = "costroid-example-catalog"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  capacity            = 2
  family              = "P"
  sku_name            = "Premium"
  shard_count         = 3
  zones               = ["1", "2"]
}

# Two replicas more than the one a shard includes, on each of two shards.
resource "azurerm_redis_cache" "orders" {
  name                 = "costroid-example-orders"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  capacity             = 1
  family               = "P"
  sku_name             = "Premium"
  shard_count          = 2
  replicas_per_primary = 3
  zones                = ["1", "2", "3"]
}

# The older name of the same argument, and a shard count of zero.
resource "azurerm_redis_cache" "search" {
  name                = "costroid-example-search"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  capacity            = 4
  family              = "P"
  sku_name            = "Premium"
  shard_count         = 0
  replicas_per_master = 2
  zones               = ["1"]
}

# Linked with the cache of the orders, which sends it a copy.
resource "azurerm_redis_cache" "copy" {
  name                 = "costroid-example-copy"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  capacity             = 1
  family               = "P"
  sku_name             = "Premium"
  shard_count          = 2
  replicas_per_primary = 1
}

resource "azurerm_redis_linked_server" "orders" {
  target_redis_cache_name     = azurerm_redis_cache.orders.name
  resource_group_name         = azurerm_resource_group.main.name
  linked_redis_cache_id       = azurerm_redis_cache.copy.id
  linked_redis_cache_location = azurerm_redis_cache.copy.location
  server_role                 = "Secondary"
}
