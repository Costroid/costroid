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

resource "terraform_data" "input" {
  input = { place = "westeurope", count = 2 }
}

resource "azurerm_redis_cache" "placeless" {
  name                = "costroid-example-placeless"
  location            = terraform_data.input.output.place
  resource_group_name = azurerm_resource_group.main.name
  capacity            = 1
  family              = "C"
  sku_name            = "Standard"
}

resource "azurerm_redis_cache" "replicated_later" {
  name                 = "costroid-example-replicated-later"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  capacity             = 1
  family               = "P"
  sku_name             = "Premium"
  replicas_per_primary = terraform_data.input.output.count
}

resource "azurerm_redis_cache" "sharded_later" {
  name                = "costroid-example-sharded-later"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  capacity            = 1
  family              = "P"
  sku_name            = "Premium"
  shard_count         = terraform_data.input.output.count
}

resource "azurerm_redis_cache" "sizeless" {
  name                = "costroid-example-sizeless"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  capacity            = terraform_data.input.output.count
  family              = "C"
  sku_name            = "Basic"
}
