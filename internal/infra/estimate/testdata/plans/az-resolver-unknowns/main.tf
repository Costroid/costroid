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

# What a value comes to is known after apply.
resource "azurerm_virtual_network" "seed" {
  name                = "seed"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = ["10.0.0.0/16"]
}

resource "azurerm_private_dns_resolver" "main" {
  name                = "main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  virtual_network_id  = azurerm_virtual_network.seed.id
}

resource "azurerm_private_dns_resolver_inbound_endpoint" "place" {
  name                    = "place"
  private_dns_resolver_id = azurerm_private_dns_resolver.main.id
  location                = length(azurerm_virtual_network.seed.id) > 0 ? "West Europe" : "North Europe"

  ip_configurations {
    subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/inbound"
  }
}

resource "azurerm_private_dns_resolver_outbound_endpoint" "place" {
  name                    = "place"
  private_dns_resolver_id = azurerm_private_dns_resolver.main.id
  location                = length(azurerm_virtual_network.seed.id) > 0 ? "West Europe" : "North Europe"
  subnet_id               = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/outbound"
}

resource "azurerm_private_dns_resolver_dns_forwarding_ruleset" "place" {
  name                                       = "place"
  resource_group_name                        = azurerm_resource_group.main.name
  private_dns_resolver_outbound_endpoint_ids = [azurerm_private_dns_resolver_outbound_endpoint.place.id]
  location                                   = length(azurerm_virtual_network.seed.id) > 0 ? "West Europe" : "North Europe"
}
