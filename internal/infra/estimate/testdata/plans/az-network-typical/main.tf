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

resource "azurerm_public_ip" "frontend" {
  name                = "frontend"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

resource "azurerm_public_ip" "anycast" {
  name                = "anycast"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  allocation_method   = "Static"
  sku                 = "Standard"
  sku_tier            = "Global"
}

# Six rules and an outbound rule: the first five rules' hourly price, and two
# rules past five.
resource "azurerm_lb" "web" {
  name                = "web"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard"

  frontend_ip_configuration {
    name                                               = "frontend"
    public_ip_address_id                               = azurerm_public_ip.frontend.id
    gateway_load_balancer_frontend_ip_configuration_id = azurerm_lb.inspect.frontend_ip_configuration[0].id
  }
}

resource "azurerm_lb_backend_address_pool" "web" {
  name            = "web"
  loadbalancer_id = azurerm_lb.web.id
}

resource "azurerm_lb_rule" "web" {
  count                          = 6
  name                           = "port-${8080 + count.index}"
  loadbalancer_id                = azurerm_lb.web.id
  protocol                       = "Tcp"
  frontend_port                  = 8080 + count.index
  backend_port                   = 8080 + count.index
  frontend_ip_configuration_name = "frontend"
  backend_address_pool_ids       = [azurerm_lb_backend_address_pool.web.id]
  # The outbound rule uses the same frontend, so the rules leave outbound
  # traffic to it.
  disable_outbound_snat = true
}

resource "azurerm_lb_outbound_rule" "web" {
  name                    = "outbound"
  loadbalancer_id         = azurerm_lb.web.id
  protocol                = "All"
  backend_address_pool_id = azurerm_lb_backend_address_pool.web.id

  frontend_ip_configuration {
    name = "frontend"
  }
}

resource "azurerm_lb" "inspect" {
  name                = "inspect"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Gateway"

  frontend_ip_configuration {
    name                          = "inspect"
    subnet_id                     = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/inspect"
    private_ip_address_allocation = "Dynamic"
  }
}

# The Gateway load balancer is chained to the web load balancer's frontend
# and to a VM's network interface: two chains, each by the hour.
resource "azurerm_public_ip" "vm" {
  name                = "vm"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  allocation_method   = "Static"
  sku                 = "Standard"
}

resource "azurerm_network_interface" "vm" {
  name                = "vm"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name

  ip_configuration {
    name                                               = "vm"
    subnet_id                                          = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/vm"
    private_ip_address_allocation                      = "Dynamic"
    public_ip_address_id                               = azurerm_public_ip.vm.id
    gateway_load_balancer_frontend_ip_configuration_id = azurerm_lb.inspect.frontend_ip_configuration[0].id
  }
}

resource "azurerm_nat_gateway" "egress" {
  name                = "egress"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = "Standard"
}
