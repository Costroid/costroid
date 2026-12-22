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

resource "azurerm_virtual_network" "main" {
  name                = "main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  address_space       = ["10.0.0.0/16"]
}

# The name is known after apply, and no price depends on it.
resource "azurerm_dns_zone" "later" {
  name                = "${substr(azurerm_virtual_network.main.id, 0, 8)}.example.com"
  resource_group_name = azurerm_resource_group.main.name
}

# How many zones there are is stated, and what they answer is not.
resource "azurerm_private_dns_zone" "many" {
  for_each            = toset(["a", "b"])
  name                = "${each.key}.example.com"
  resource_group_name = azurerm_resource_group.main.name
}
