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

resource "terraform_data" "later" {}

locals {
  # Known only once the apply runs.
  later = terraform_data.later.id
}

resource "azurerm_search_service" "tier" {
  name                = "example-tier"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = local.later
}

resource "azurerm_search_service" "size" {
  name                = "example-size"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "standard"
  replica_count       = local.later == "x" ? 1 : 2
}

resource "azurerm_search_service" "split" {
  name                = "example-split"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "standard"
  partition_count     = local.later == "x" ? 1 : 2
}

resource "azurerm_search_service" "place" {
  name                = "example-place"
  resource_group_name = azurerm_resource_group.main.name
  location            = local.later
  sku                 = "basic"
}
