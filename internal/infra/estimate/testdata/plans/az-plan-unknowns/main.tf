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

resource "azurerm_service_plan" "unstated" {
  name                = "unstated"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "P1v3"
}

resource "azurerm_service_plan" "scaled" {
  name                = "scaled"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "P1v2"
  worker_count        = 2
}

resource "azurerm_monitor_autoscale_setting" "scaled" {
  name                = "scaled"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_service_plan.scaled.id

  profile {
    name = "default"
    capacity {
      default = 3
      minimum = 3
      maximum = 10
    }
  }
}

resource "azurerm_service_plan" "functions" {
  name                = "functions"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Windows"
  sku_name            = "EP1"
}

resource "azurerm_service_plan" "consumption" {
  name                = "consumption"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "Y1"
}

resource "azurerm_service_plan" "shared" {
  name                = "shared"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Windows"
  sku_name            = "SHARED"
}

resource "azurerm_service_plan" "containers" {
  name                = "containers"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "WindowsContainer"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "unsold" {
  name                = "unsold"
  resource_group_name = azurerm_resource_group.main.name
  location            = "Italy North"
  os_type             = "Linux"
  sku_name            = "I1mv2"
  worker_count        = 1
}

resource "azurerm_service_plan" "older" {
  name                = "older"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Windows"
  sku_name            = "I1"
  worker_count        = 1
}

resource "azurerm_virtual_network" "seed" {
  name                = "seed"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = ["10.0.0.0/16"]
}

resource "azurerm_service_plan" "sized" {
  name                = "sized"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = length(azurerm_virtual_network.seed.guid) > 0 ? 2 : 1
}
