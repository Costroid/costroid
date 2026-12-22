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

resource "azurerm_stream_analytics_job" "standard" {
  name                = "standard"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  streaming_units     = 6

  transformation_query = "SELECT * INTO [out] FROM [in]"
}

# Two thirds of a unit, for part of the month.
resource "azurerm_stream_analytics_job" "third" {
  name                = "third"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku_name            = "StandardV2"
  streaming_units     = 7

  transformation_query = "SELECT * INTO [out] FROM [in]"
}

resource "azurerm_stream_analytics_job" "tiny" {
  name                = "tiny"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku_name            = "StandardV2"
  streaming_units     = 3

  transformation_query = "SELECT * INTO [out] FROM [in]"
}

# Twelve units, past both steps of the price.
resource "azurerm_stream_analytics_job" "large" {
  name                = "large"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku_name            = "StandardV2"
  streaming_units     = 120

  transformation_query = "SELECT * INTO [out] FROM [in]"
}

resource "azurerm_stream_analytics_job" "clustered" {
  name                        = "clustered"
  resource_group_name         = azurerm_resource_group.main.name
  location                    = azurerm_resource_group.main.location
  streaming_units             = 12
  stream_analytics_cluster_id = azurerm_stream_analytics_cluster.main.id

  transformation_query = "SELECT * INTO [out] FROM [in]"
}

resource "azurerm_stream_analytics_job" "edge" {
  name                = "edge"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  type                = "Edge"

  transformation_query = "SELECT * INTO [out] FROM [in]"
}

resource "azurerm_stream_analytics_job" "edge_unstated" {
  name                = "edge_unstated"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  type                = "Edge"

  transformation_query = "SELECT * INTO [out] FROM [in]"
}

resource "azurerm_stream_analytics_cluster" "main" {
  name                = "main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  streaming_capacity  = 36
}
