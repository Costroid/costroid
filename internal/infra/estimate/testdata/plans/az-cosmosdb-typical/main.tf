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

# Two regions, the first with availability zones.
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
    zone_redundant    = true
  }
  geo_location {
    location          = "North Europe"
    failover_priority = 1
  }
  backup {
    type = "Continuous"
    tier = "Continuous30Days"
  }
}

resource "azurerm_cosmosdb_sql_database" "shop" {
  name                = "shop"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.main.name
}

resource "azurerm_cosmosdb_sql_container" "orders" {
  name                = "orders"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.main.name
  database_name       = azurerm_cosmosdb_sql_database.shop.name
  partition_key_paths = ["/id"]
  throughput          = 1200
}

# Autoscale, above its least on average.
resource "azurerm_cosmosdb_sql_container" "events" {
  name                = "events"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.main.name
  database_name       = azurerm_cosmosdb_sql_database.shop.name
  partition_key_paths = ["/id"]
  autoscale_settings {
    max_throughput = 10000
  }
}

# Autoscale that never leaves its least.
resource "azurerm_cosmosdb_sql_container" "quiet" {
  name                = "quiet"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.main.name
  database_name       = azurerm_cosmosdb_sql_database.shop.name
  partition_key_paths = ["/id"]
  autoscale_settings {
    max_throughput = 4000
  }
}

resource "azurerm_cosmosdb_sql_dedicated_gateway" "main" {
  cosmosdb_account_id = azurerm_cosmosdb_account.main.id
  instance_size       = "Cosmos.D8s"
  instance_count      = 2
}

# Both regions take writes.
resource "azurerm_cosmosdb_account" "world" {
  name                = "example-world"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  offer_type          = "Standard"
  consistency_policy {
    consistency_level = "Session"
  }
  geo_location {
    location          = azurerm_resource_group.main.location
    failover_priority = 0
    zone_redundant    = true
  }
  geo_location {
    location          = "Italy North"
    failover_priority = 1
  }
  multiple_write_locations_enabled = true
  backup {
    type                = "Periodic"
    interval_in_minutes = 240
    retention_in_hours  = 8
  }
}

resource "azurerm_cosmosdb_sql_database" "world" {
  name                = "world"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.world.name
  throughput          = 2000
}

resource "azurerm_cosmosdb_sql_container" "visits" {
  name                = "visits"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.world.name
  database_name       = azurerm_cosmosdb_sql_database.world.name
  partition_key_paths = ["/id"]
  autoscale_settings {
    max_throughput = 20000
  }
}

# Serverless: charged by the request.
resource "azurerm_cosmosdb_account" "lists" {
  name                = "example-lists"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  offer_type          = "Standard"
  consistency_policy {
    consistency_level = "Session"
  }
  geo_location {
    location          = "North Europe"
    failover_priority = 0
    zone_redundant    = true
  }
  capabilities {
    name = "EnableServerless"
  }
}

resource "azurerm_cosmosdb_sql_database" "lists" {
  name                = "lists"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.lists.name
}

resource "azurerm_cosmosdb_sql_container" "items" {
  name                = "items"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.lists.name
  database_name       = azurerm_cosmosdb_sql_database.lists.name
  partition_key_paths = ["/id"]
}

resource "azurerm_cosmosdb_account" "mongo" {
  name                = "example-mongo"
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
  kind = "MongoDB"
  capabilities {
    name = "EnableMongo"
  }
  backup {
    type                = "Periodic"
    interval_in_minutes = 240
    retention_in_hours  = 24
  }
  analytical_storage_enabled = true
}

resource "azurerm_cosmosdb_mongo_database" "app" {
  name                = "app"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.mongo.name
  throughput          = 500
}

resource "azurerm_cosmosdb_mongo_collection" "users" {
  name                = "users"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.mongo.name
  database_name       = azurerm_cosmosdb_mongo_database.app.name
  index {
    keys   = ["_id"]
    unique = true
  }
  throughput          = 600
}

resource "azurerm_cosmosdb_account" "graph" {
  name                = "example-graph"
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
  capabilities {
    name = "EnableGremlin"
  }
  free_tier_enabled = true
  backup {
    type = "Continuous"
    tier = "Continuous7Days"
  }
}

resource "azurerm_cosmosdb_gremlin_database" "people" {
  name                = "people"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.graph.name
  throughput          = 700
}

resource "azurerm_cosmosdb_gremlin_graph" "friends" {
  name                = "friends"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.graph.name
  database_name       = azurerm_cosmosdb_gremlin_database.people.name
  partition_key_path  = "/id"
  throughput          = 800
}

resource "azurerm_cosmosdb_account" "wide" {
  name                = "example-wide"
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
  capabilities {
    name = "EnableCassandra"
  }
}

resource "azurerm_cosmosdb_cassandra_keyspace" "metrics" {
  name                = "metrics"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.wide.name
  throughput          = 900
}

resource "azurerm_cosmosdb_account" "keys" {
  name                = "example-keys"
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
  capabilities {
    name = "EnableTable"
  }
}

resource "azurerm_cosmosdb_table" "settings" {
  name                = "settings"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.keys.name
  throughput          = 1000
}

# States no throughput, and the account is not serverless.
resource "azurerm_cosmosdb_table" "unstated" {
  name                = "unstated"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.keys.name
}

resource "azurerm_cosmosdb_sql_database" "bare" {
  name                = "bare"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.world.name
}

# Neither does its database.
resource "azurerm_cosmosdb_sql_container" "bare" {
  name                = "bare"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.world.name
  database_name       = azurerm_cosmosdb_sql_database.bare.name
  partition_key_paths = ["/id"]
}

resource "azurerm_cosmosdb_sql_database" "elastic" {
  name                = "elastic"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.world.name
  autoscale_settings {
    max_throughput = 1000
  }
}

resource "azurerm_cosmosdb_sql_container" "sharing" {
  name                = "sharing"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.world.name
  database_name       = azurerm_cosmosdb_sql_database.elastic.name
  partition_key_paths = ["/id"]
}

resource "azurerm_cosmosdb_account" "requests" {
  name                = "example-requests"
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
  capabilities {
    name = "EnableTable"
  }
  capabilities {
    name = "EnableServerless"
  }
  backup {
    type = "Continuous"
  }
}

resource "azurerm_cosmosdb_table" "requests" {
  name                = "requests"
  resource_group_name = azurerm_resource_group.main.name
  account_name        = azurerm_cosmosdb_account.requests.name
}
