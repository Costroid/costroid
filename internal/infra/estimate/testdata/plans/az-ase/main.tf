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

resource "azurerm_subnet" "main" {
  count                = 3
  name                 = "ase-${count.index}"
  resource_group_name  = azurerm_resource_group.main.name
  virtual_network_name = azurerm_virtual_network.main.name
  address_prefixes     = ["10.0.${count.index}.0/24"]

  delegation {
    name = "ase"

    service_delegation {
      name = "Microsoft.Web/hostingEnvironments"
    }
  }
}

# No plan runs in it.
resource "azurerm_app_service_environment_v3" "empty" {
  name                = "example-empty"
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = azurerm_subnet.main[0].id
}

resource "azurerm_app_service_environment_v3" "used" {
  name                = "example-used"
  resource_group_name = azurerm_resource_group.main.name
  subnet_id           = azurerm_subnet.main[1].id
  zone_redundant      = true
}

# On two hosts of its own.
resource "azurerm_app_service_environment_v3" "hosts" {
  name                 = "example-hosts"
  resource_group_name  = azurerm_resource_group.main.name
  subnet_id            = azurerm_subnet.main[2].id
  dedicated_host_count = 2
}

resource "azurerm_service_plan" "used" {
  name                       = "used"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  app_service_environment_id = azurerm_app_service_environment_v3.used.id
  os_type                    = "Linux"
  sku_name                   = "I1v2"
  worker_count               = 3
}

resource "azurerm_service_plan" "hosts" {
  name                       = "hosts"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  app_service_environment_id = azurerm_app_service_environment_v3.hosts.id
  os_type                    = "Windows"
  sku_name                   = "I2v2"
}
