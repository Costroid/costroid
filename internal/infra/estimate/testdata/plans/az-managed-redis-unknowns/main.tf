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

resource "azurerm_managed_redis" "size" {
  name                = "example-size"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku_name            = local.later

  default_database {}
}

resource "azurerm_managed_redis" "nodes" {
  name                      = "example-nodes"
  resource_group_name       = azurerm_resource_group.main.name
  location                  = azurerm_resource_group.main.location
  sku_name                  = "Balanced_B5"
  high_availability_enabled = local.later == "x"

  default_database {}
}

resource "azurerm_managed_redis" "place" {
  name                = "example-place"
  resource_group_name = azurerm_resource_group.main.name
  location            = local.later
  sku_name            = "Balanced_B5"

  default_database {}
}
