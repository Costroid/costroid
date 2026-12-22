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

# The provider's default is 16 addresses.
resource "azurerm_public_ip_prefix" "main" {
  name                = "main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
}

resource "azurerm_public_ip_prefix" "global" {
  name                = "global"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  prefix_length       = 31
  sku_tier            = "Global"
}

resource "azurerm_public_ip_prefix" "second" {
  name                = "second"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  prefix_length       = 29
  sku                 = "StandardV2"
}

resource "azurerm_public_ip_prefix" "six" {
  name                = "six"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  prefix_length       = 127
  ip_version          = "IPv6"
}

# Cut from a range the customer brought to Azure.
resource "azurerm_public_ip_prefix" "brought" {
  name                = "brought"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  prefix_length       = 28
  custom_ip_prefix_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/customIPPrefixes/brought"
}

# One of the first prefix's addresses, which the prefix pays for.
resource "azurerm_public_ip" "from_prefix" {
  name                = "from-prefix"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  allocation_method   = "Static"
  public_ip_prefix_id = azurerm_public_ip_prefix.main.id
}

resource "azurerm_public_ip" "alone" {
  name                = "alone"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  allocation_method   = "Static"
}
