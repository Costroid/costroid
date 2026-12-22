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

resource "azurerm_virtual_network" "hub" {
  name                = "costroid-example-hub"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = ["10.0.0.0/16"]
}

resource "azurerm_subnet" "gateway" {
  name                 = "GatewaySubnet"
  resource_group_name  = azurerm_resource_group.main.name
  virtual_network_name = azurerm_virtual_network.hub.name
  address_prefixes     = ["10.0.0.0/27"]
}

resource "azurerm_public_ip" "office" {
  name                = "costroid-example-office"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

resource "azurerm_public_ip" "branches" {
  name                = "costroid-example-branches"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

resource "azurerm_public_ip" "people" {
  name                = "costroid-example-people"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

resource "azurerm_public_ip" "few" {
  name                = "costroid-example-few"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

resource "azurerm_public_ip" "lab" {
  name                = "costroid-example-lab"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

resource "azurerm_local_network_gateway" "office" {
  name                = "costroid-example-office"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  gateway_address     = "203.0.113.7"
  address_space       = ["10.9.0.0/16"]
}

# Eleven connections, one more than the price of the gateway includes.
resource "azurerm_virtual_network_gateway" "branches" {
  name                = "costroid-example-branches"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "Vpn"
  sku                 = "VpnGw2AZ"

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
    public_ip_address_id          = azurerm_public_ip.branches.id
  }
}

resource "azurerm_virtual_network_gateway_connection" "branches" {
  count                      = 11
  name                       = "costroid-example-branches-${count.index}"
  location                   = azurerm_resource_group.main.location
  resource_group_name        = azurerm_resource_group.main.name
  type                       = "IPsec"
  virtual_network_gateway_id = azurerm_virtual_network_gateway.branches.id
  local_network_gateway_id   = azurerm_local_network_gateway.office.id
}

# Ten, which it includes.
resource "azurerm_virtual_network_gateway" "office" {
  name                = "costroid-example-office"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "Vpn"
  sku                 = "VpnGw3"

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
    public_ip_address_id          = azurerm_public_ip.office.id
  }
}

resource "azurerm_virtual_network_gateway_connection" "office" {
  count                      = 10
  name                       = "costroid-example-office-${count.index}"
  location                   = azurerm_resource_group.main.location
  resource_group_name        = azurerm_resource_group.main.name
  type                       = "IPsec"
  virtual_network_gateway_id = azurerm_virtual_network_gateway.office.id
  local_network_gateway_id   = azurerm_local_network_gateway.office.id
}

resource "azurerm_virtual_network_gateway" "people" {
  name                = "costroid-example-people"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "Vpn"
  sku                 = "VpnGw1"

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
    public_ip_address_id          = azurerm_public_ip.people.id
  }

  vpn_client_configuration {
    address_space        = ["10.8.0.0/20"]
    vpn_client_protocols = ["OpenVPN"]
    aad_tenant           = "https://login.microsoftonline.com/00000000-0000-0000-0000-000000000000"
    aad_audience         = "00000000-0000-0000-0000-000000000000"
    aad_issuer           = "https://sts.windows.net/00000000-0000-0000-0000-000000000000/"
  }
}

resource "azurerm_virtual_network_gateway" "few" {
  name                = "costroid-example-few"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "Vpn"
  sku                 = "VpnGw1AZ"

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
    public_ip_address_id          = azurerm_public_ip.few.id
  }

  vpn_client_configuration {
    address_space        = ["10.8.0.0/20"]
    vpn_client_protocols = ["OpenVPN"]
    aad_tenant           = "https://login.microsoftonline.com/00000000-0000-0000-0000-000000000000"
    aad_audience         = "00000000-0000-0000-0000-000000000000"
    aad_issuer           = "https://sts.windows.net/00000000-0000-0000-0000-000000000000/"
  }
}

resource "azurerm_virtual_network_gateway" "lab" {
  name                = "costroid-example-lab"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "Vpn"
  sku                 = "Basic"

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
    public_ip_address_id          = azurerm_public_ip.lab.id
  }

  vpn_client_configuration {
    address_space        = ["10.8.0.0/20"]
    vpn_client_protocols = ["OpenVPN"]
    aad_tenant           = "https://login.microsoftonline.com/00000000-0000-0000-0000-000000000000"
    aad_audience         = "00000000-0000-0000-0000-000000000000"
    aad_issuer           = "https://sts.windows.net/00000000-0000-0000-0000-000000000000/"
  }
}

resource "azurerm_virtual_network_gateway" "circuit" {
  name                = "costroid-example-circuit"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "ExpressRoute"
  sku                 = "ErGw2AZ"

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
  }
}

resource "azurerm_virtual_network_gateway" "high" {
  name                = "costroid-example-high"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "ExpressRoute"
  sku                 = "HighPerformance"

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
  }
}

resource "azurerm_virtual_network_gateway" "standard" {
  name                = "costroid-example-standard"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "ExpressRoute"
  sku                 = "Standard"

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
  }
}

resource "azurerm_virtual_network_gateway" "ultra" {
  name                = "costroid-example-ultra"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "ExpressRoute"
  sku                 = "UltraPerformance"

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
  }
}

# A fixed size, and one that scales.
resource "azurerm_virtual_network_gateway" "fixed" {
  name                = "costroid-example-fixed"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "ExpressRoute"
  sku                 = "ErGwScale"
  minimum_scale_unit  = 4
  maximum_scale_unit  = 4

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
  }
}

resource "azurerm_virtual_network_gateway" "scaled" {
  name                = "costroid-example-scaled"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "ExpressRoute"
  sku                 = "ErGwScale"
  minimum_scale_unit  = 2
  maximum_scale_unit  = 10

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
  }
}

resource "azurerm_virtual_network_gateway" "unmeasured" {
  name                = "costroid-example-unmeasured"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  type                = "ExpressRoute"
  sku                 = "ErGwScale"
  minimum_scale_unit  = 3
  maximum_scale_unit  = 12

  ip_configuration {
    name                          = "default"
    subnet_id                     = azurerm_subnet.gateway.id
    private_ip_address_allocation = "Dynamic"
  }
}
