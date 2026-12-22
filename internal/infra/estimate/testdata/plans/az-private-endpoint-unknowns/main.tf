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

resource "azurerm_subnet" "private" {
  name                 = "private"
  resource_group_name  = azurerm_resource_group.main.name
  virtual_network_name = azurerm_virtual_network.main.name
  address_prefixes     = ["10.0.1.0/24"]
}

resource "azurerm_mssql_server" "main" {
  name                         = "example-main"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  version                      = "12.0"
  administrator_login          = "example"
  administrator_login_password = "Invented-1234"
}

# Where it is, is known after apply. Azure states one price for every region.
resource "azurerm_private_endpoint" "later" {
  name                = "example-later"
  resource_group_name = azurerm_resource_group.main.name
  location            = length(azurerm_virtual_network.main.id) > 0 ? "West Europe" : "North Europe"
  subnet_id           = azurerm_subnet.private.id
  private_service_connection {
    name                           = "later"
    is_manual_connection           = false
    private_connection_resource_id = azurerm_mssql_server.main.id
    subresource_names              = ["sqlServer"]
  }
}

# A direct connection to an address is charged, and no mapping prices it.
resource "azurerm_private_link_service" "direct" {
  name                   = "example-direct"
  resource_group_name    = azurerm_resource_group.main.name
  location               = azurerm_resource_group.main.location
  destination_ip_address = "10.0.9.4"
  nat_ip_configuration {
    name      = "primary"
    primary   = true
    subnet_id = azurerm_subnet.private.id
  }
}
