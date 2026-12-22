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

resource "azurerm_virtual_wan" "main" {
  name                = "main"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
}

resource "azurerm_virtual_hub" "main" {
  name                                   = "main"
  location                               = azurerm_resource_group.main.location
  resource_group_name                    = azurerm_resource_group.main.name
  virtual_wan_id                         = azurerm_virtual_wan.main.id
  address_prefix                         = "10.0.0.0/23"
  virtual_router_auto_scale_min_capacity = 5
}

# The usage file states what its router runs.
resource "azurerm_virtual_hub" "north" {
  name                = "north"
  location            = "North Europe"
  resource_group_name = azurerm_resource_group.main.name
  virtual_wan_id      = azurerm_virtual_wan.main.id
  address_prefix      = "10.1.0.0/23"
}

# Route maps give the hub another price.
resource "azurerm_virtual_hub" "mapped" {
  name                = "mapped"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_wan_id      = azurerm_virtual_wan.main.id
  address_prefix      = "10.2.0.0/23"
  sku                 = "Standard"
}

resource "azurerm_route_map" "main" {
  name           = "main"
  virtual_hub_id = azurerm_virtual_hub.mapped.id
}

resource "azurerm_virtual_hub" "partner" {
  name                = "partner"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_wan_id      = azurerm_virtual_wan.main.id
  address_prefix      = "10.3.0.0/23"
}

resource "azurerm_virtual_hub_security_partner_provider" "main" {
  name                   = "main"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  virtual_hub_id         = azurerm_virtual_hub.partner.id
  security_provider_name = "IBoss"
}

resource "azurerm_virtual_wan" "basic" {
  name                = "basic"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "Basic"
}

resource "azurerm_virtual_hub" "basic" {
  name                = "basic"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_wan_id      = azurerm_virtual_wan.basic.id
  address_prefix      = "10.4.0.0/23"
}

resource "azurerm_virtual_hub" "stated" {
  name                = "stated"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_wan_id      = azurerm_virtual_wan.main.id
  address_prefix      = "10.5.0.0/23"
  sku                 = "Basic"
}

# Its virtual WAN is not in the plan.
resource "azurerm_virtual_hub" "elsewhere" {
  name                                   = "elsewhere"
  location                               = azurerm_resource_group.main.location
  resource_group_name                    = azurerm_resource_group.main.name
  virtual_wan_id                         = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/virtualWans/shared"
  address_prefix                         = "10.6.0.0/23"
  virtual_router_auto_scale_min_capacity = 3
}

resource "azurerm_vpn_gateway" "main" {
  name                = "main"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_hub_id      = azurerm_virtual_hub.main.id
  scale_unit          = 3
}

resource "azurerm_vpn_gateway" "north" {
  name                = "north"
  location            = "North Europe"
  resource_group_name = azurerm_resource_group.main.name
  virtual_hub_id      = azurerm_virtual_hub.north.id
}

resource "azurerm_vpn_site" "office" {
  name                = "office"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_wan_id      = azurerm_virtual_wan.main.id
  address_cidrs       = ["10.20.0.0/24"]

  link {
    name       = "first"
    ip_address = "203.0.113.10"
  }

  link {
    name       = "second"
    ip_address = "203.0.113.11"
  }
}

# A branch is one connection, whatever the number of its links.
resource "azurerm_vpn_gateway_connection" "office" {
  name               = "office"
  vpn_gateway_id     = azurerm_vpn_gateway.main.id
  remote_vpn_site_id = azurerm_vpn_site.office.id

  vpn_link {
    name             = "first"
    vpn_site_link_id = azurerm_vpn_site.office.link[0].id
  }

  vpn_link {
    name             = "second"
    vpn_site_link_id = azurerm_vpn_site.office.link[1].id
  }
}

# The gateway of this one is not in the plan.
resource "azurerm_vpn_gateway_connection" "elsewhere" {
  name               = "elsewhere"
  vpn_gateway_id     = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/vpnGateways/shared"
  remote_vpn_site_id = azurerm_vpn_site.office.id

  vpn_link {
    name             = "first"
    vpn_site_link_id = azurerm_vpn_site.office.link[0].id
  }
}

resource "azurerm_express_route_gateway" "small" {
  name                = "small"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_hub_id      = azurerm_virtual_hub.main.id
  scale_units         = 5
}

resource "azurerm_express_route_gateway" "large" {
  name                = "large"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_hub_id      = azurerm_virtual_hub.mapped.id
  scale_units         = 6
}

resource "azurerm_express_route_connection" "office" {
  name                             = "office"
  express_route_gateway_id         = azurerm_express_route_gateway.small.id
  express_route_circuit_peering_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/expressRouteCircuits/shared/peerings/AzurePrivatePeering"
}

# The plan does not hold the gateway.
resource "azurerm_express_route_connection" "shared" {
  name                             = "shared"
  express_route_gateway_id         = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/expressRouteGateways/shared"
  express_route_circuit_peering_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/expressRouteCircuits/shared/peerings/AzurePrivatePeering"
}

resource "azurerm_vpn_server_configuration" "users" {
  name                     = "users"
  location                 = azurerm_resource_group.main.location
  resource_group_name      = azurerm_resource_group.main.name
  vpn_authentication_types = ["Radius"]

  radius {
    server {
      address = "10.20.0.10"
      secret  = "invented"
      score   = 1
    }
  }
}

resource "azurerm_point_to_site_vpn_gateway" "users" {
  name                        = "users"
  location                    = azurerm_resource_group.main.location
  resource_group_name         = azurerm_resource_group.main.name
  virtual_hub_id              = azurerm_virtual_hub.main.id
  vpn_server_configuration_id = azurerm_vpn_server_configuration.users.id
  scale_unit                  = 2

  connection_configuration {
    name = "users"

    vpn_client_address_pool {
      address_prefixes = ["10.30.0.0/24"]
    }
  }
}

resource "azurerm_virtual_network" "apps" {
  name                = "apps"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = ["10.40.0.0/16"]
}

resource "azurerm_virtual_network" "data" {
  name                = "data"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = ["10.41.0.0/16"]
}

resource "azurerm_virtual_network" "north" {
  name                = "north"
  location            = "North Europe"
  resource_group_name = azurerm_resource_group.main.name
  address_space       = ["10.42.0.0/16"]
}

resource "azurerm_virtual_hub_connection" "apps" {
  name                      = "apps"
  virtual_hub_id            = azurerm_virtual_hub.main.id
  remote_virtual_network_id = azurerm_virtual_network.apps.id
}

# The network and the hub are in two regions.
resource "azurerm_virtual_hub_connection" "north" {
  name                      = "north"
  virtual_hub_id            = azurerm_virtual_hub.main.id
  remote_virtual_network_id = azurerm_virtual_network.north.id
}

resource "azurerm_virtual_network_peering" "apps" {
  name                      = "apps"
  resource_group_name       = azurerm_resource_group.main.name
  virtual_network_name      = azurerm_virtual_network.apps.name
  remote_virtual_network_id = azurerm_virtual_network.data.id
}

# No usage is stated.
resource "azurerm_virtual_network_peering" "data" {
  name                      = "data"
  resource_group_name       = azurerm_resource_group.main.name
  virtual_network_name      = azurerm_virtual_network.data.name
  remote_virtual_network_id = azurerm_virtual_network.apps.id
}

resource "azurerm_virtual_network_peering" "north" {
  name                      = "north"
  resource_group_name       = azurerm_resource_group.main.name
  virtual_network_name      = azurerm_virtual_network.apps.name
  remote_virtual_network_id = azurerm_virtual_network.north.id
}

resource "azurerm_virtual_network_peering" "elsewhere" {
  name                      = "elsewhere"
  resource_group_name       = azurerm_resource_group.main.name
  virtual_network_name      = azurerm_virtual_network.apps.name
  remote_virtual_network_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/virtualNetworks/shared"
}
