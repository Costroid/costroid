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

resource "azurerm_express_route_circuit" "place" {
  name                  = "place"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = length(azurerm_virtual_network.seed.id) > 0 ? "Amsterdam" : "Dubai"
  bandwidth_in_mbps     = 50

  sku {
    tier   = "Standard"
    family = "MeteredData"
  }
}

resource "azurerm_express_route_circuit" "size" {
  name                  = "size"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = "Amsterdam"
  bandwidth_in_mbps     = length(azurerm_virtual_network.seed.id) > 0 ? 50 : 500

  sku {
    tier   = "Standard"
    family = "MeteredData"
  }
}

resource "azurerm_express_route_circuit" "tier" {
  name                  = "tier"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = "Amsterdam"
  bandwidth_in_mbps     = 50

  sku {
    tier   = length(azurerm_virtual_network.seed.id) > 0 ? "Standard" : "Premium"
    family = "MeteredData"
  }
}

resource "azurerm_express_route_circuit" "family" {
  name                  = "family"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = "Amsterdam"
  bandwidth_in_mbps     = 50

  sku {
    tier   = "Standard"
    family = length(azurerm_virtual_network.seed.id) > 0 ? "MeteredData" : "UnlimitedData"
  }
}

# On a port, with a tier that is not known.
resource "azurerm_express_route_circuit" "port" {
  name                  = "port"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  express_route_port_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/expressRoutePorts/main"
  bandwidth_in_gbps     = 10

  sku {
    tier   = length(azurerm_virtual_network.seed.id) > 0 ? "Standard" : "Premium"
    family = "UnlimitedData"
  }
}

# Their zone is in the usage file.
resource "azurerm_express_route_port" "port_place" {
  name                = "port_place"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  peering_location    = length(azurerm_virtual_network.seed.id) > 0 ? "Equinix-Seattle-SE2" : "Amsterdam Metro"
  bandwidth_in_gbps   = 10
  encapsulation       = "Dot1Q"
  billing_type        = "MeteredData"
}

resource "azurerm_express_route_port" "port_size" {
  name                = "port_size"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  peering_location    = "Equinix-Seattle-SE2"
  bandwidth_in_gbps   = length(azurerm_virtual_network.seed.id) > 0 ? 10 : 100
  encapsulation       = "Dot1Q"
  billing_type        = "MeteredData"
}

resource "azurerm_express_route_port" "port_plan" {
  name                = "port_plan"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  peering_location    = "Equinix-Seattle-SE2"
  bandwidth_in_gbps   = 10
  encapsulation       = "Dot1Q"
  billing_type        = length(azurerm_virtual_network.seed.id) > 0 ? "MeteredData" : "UnlimitedData"
}
