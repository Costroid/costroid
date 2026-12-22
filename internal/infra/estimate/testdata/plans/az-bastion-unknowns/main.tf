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

resource "azurerm_public_ip" "bastion" {
  name                = "bastion"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  allocation_method   = "Static"
}

resource "azurerm_bastion_host" "sku" {
  name                = "sku"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = length(azurerm_virtual_network.seed.id) > 0 ? "Basic" : "Standard"

  ip_configuration {
    name                 = "main"
    subnet_id            = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/sku/subnets/AzureBastionSubnet"
    public_ip_address_id = azurerm_public_ip.bastion.id
  }
}

resource "azurerm_bastion_host" "units" {
  name                = "units"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard"
  scale_units         = length(azurerm_virtual_network.seed.id) > 0 ? 2 : 3

  ip_configuration {
    name                 = "main"
    subnet_id            = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/units/subnets/AzureBastionSubnet"
    public_ip_address_id = azurerm_public_ip.bastion.id
  }
}

resource "azurerm_bastion_host" "place" {
  name                = "place"
  location            = length(azurerm_virtual_network.seed.id) > 0 ? "West Europe" : "North Europe"
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Basic"

  ip_configuration {
    name                 = "main"
    subnet_id            = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/place/subnets/AzureBastionSubnet"
    public_ip_address_id = azurerm_public_ip.bastion.id
  }
}
