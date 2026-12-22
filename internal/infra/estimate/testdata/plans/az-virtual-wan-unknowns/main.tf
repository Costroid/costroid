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

resource "azurerm_virtual_wan" "main" {
  name                = "main"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
}

resource "azurerm_virtual_wan" "type" {
  name                = "type"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = length(azurerm_virtual_network.seed.id) > 0 ? "Standard" : "Basic"
}

resource "azurerm_virtual_hub" "type" {
  name                = "type"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_wan_id      = azurerm_virtual_wan.type.id
  address_prefix      = "10.1.0.0/23"
}

# It states its SKU, and the plan does not hold the value.
resource "azurerm_virtual_hub" "sku" {
  name                = "sku"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_wan_id      = azurerm_virtual_wan.main.id
  address_prefix      = "10.4.0.0/23"
  sku                 = length(azurerm_virtual_network.seed.id) > 0 ? "Standard" : "Basic"
}

resource "azurerm_virtual_hub" "units" {
  name                                   = "units"
  location                               = azurerm_resource_group.main.location
  resource_group_name                    = azurerm_resource_group.main.name
  virtual_wan_id                         = azurerm_virtual_wan.main.id
  address_prefix                         = "10.2.0.0/23"
  virtual_router_auto_scale_min_capacity = length(azurerm_virtual_network.seed.id) > 0 ? 3 : 2
}

resource "azurerm_virtual_hub" "place" {
  name                = "place"
  location            = length(azurerm_virtual_network.seed.id) > 0 ? "West Europe" : "North Europe"
  resource_group_name = azurerm_resource_group.main.name
  virtual_wan_id      = azurerm_virtual_wan.main.id
  address_prefix      = "10.3.0.0/23"
}

resource "azurerm_vpn_gateway" "units" {
  name                = "units"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_hub_id      = azurerm_virtual_hub.units.id
  scale_unit          = length(azurerm_virtual_network.seed.id) > 0 ? 2 : 1
}

resource "azurerm_vpn_gateway" "place" {
  name                = "place"
  location            = length(azurerm_virtual_network.seed.id) > 0 ? "West Europe" : "North Europe"
  resource_group_name = azurerm_resource_group.main.name
  virtual_hub_id      = azurerm_virtual_hub.place.id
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
}

resource "azurerm_vpn_gateway_connection" "place" {
  name               = "place"
  vpn_gateway_id     = azurerm_vpn_gateway.place.id
  remote_vpn_site_id = azurerm_vpn_site.office.id

  vpn_link {
    name             = "first"
    vpn_site_link_id = azurerm_vpn_site.office.link[0].id
  }
}

resource "azurerm_express_route_gateway" "units" {
  name                = "units"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  virtual_hub_id      = azurerm_virtual_hub.units.id
  scale_units         = length(azurerm_virtual_network.seed.id) > 0 ? 6 : 1
}

resource "azurerm_virtual_hub_connection" "place" {
  name                      = "place"
  virtual_hub_id            = azurerm_virtual_hub.place.id
  remote_virtual_network_id = azurerm_virtual_network.seed.id
}
