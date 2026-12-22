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

resource "azurerm_virtual_network" "seed" {
  name                = "seed"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  address_space       = ["10.0.0.0/16"]
}

# Neither the tier nor the units are known.
resource "azurerm_api_management" "later" {
  name                = "example-later"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = length(azurerm_virtual_network.seed.id) > 0 ? "Premium_1" : "Developer_1"
}

# The units of the second region are not known.
resource "azurerm_api_management" "regions" {
  name                = "example-regions"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "Premium_1"
  additional_location {
    location = "North Europe"
    capacity = length(azurerm_virtual_network.seed.id) > 0 ? 2 : 1
  }
}

resource "azurerm_api_management_gateway" "later" {
  name              = "later"
  api_management_id = azurerm_api_management.later.id
  location_data {
    name = "Data centre"
  }
}

# No usage is stated.
resource "azurerm_api_management" "requests" {
  name                = "example-requests"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "BasicV2_2"
}

# Azure lists no price for this tier in this region.
resource "azurerm_api_management" "missing" {
  name                = "example-missing"
  resource_group_name = azurerm_resource_group.main.name
  location            = "Italy North"
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "PremiumV2_1"
}

resource "azurerm_api_management_workspace" "requests" {
  count             = 2
  name              = "requests-${count.index}"
  api_management_id = azurerm_api_management.requests.id
  display_name      = "Team ${count.index}"
}

resource "azurerm_api_management_standalone_gateway" "later" {
  name                = "example-later"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku {
    name     = "WorkspaceGatewayPremium"
    capacity = length(azurerm_virtual_network.seed.id) > 0 ? 2 : 1
  }
}
