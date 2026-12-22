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

resource "terraform_data" "known_later" {}

# The tier is not known until apply.
resource "azurerm_app_configuration" "tier" {
  name                = "tier-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = length(terraform_data.known_later.id) > 0 ? "standard" : "free"
}

# How many replicas there are is not known until apply.
resource "azurerm_app_configuration" "replicas" {
  name                = "replicas"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "premium"

  dynamic "replica" {
    for_each = toset([terraform_data.known_later.id])
    content {
      name     = "north"
      location = "North Europe"
    }
  }
}
