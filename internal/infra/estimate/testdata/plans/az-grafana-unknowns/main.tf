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

resource "azurerm_dashboard_grafana" "later" {
  name                    = "example-later"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  grafana_major_version   = "12"
  zone_redundancy_enabled = length(terraform_data.known_later.id) > 0
  sku_size                = length(terraform_data.known_later.id) > 0 ? "X2" : "X1"
}
