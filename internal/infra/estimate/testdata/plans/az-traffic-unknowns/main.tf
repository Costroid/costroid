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

resource "terraform_data" "place" {
  input = "westeurope"
}

resource "azurerm_service_plan" "placeless" {
  name                = "placeless"
  resource_group_name = azurerm_resource_group.main.name
  location            = terraform_data.place.output
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "unnamed" {
  name                = "unnamed"
  resource_group_name = azurerm_resource_group.main.name
  location            = "westeurope"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "unmeasured" {
  name                = "unmeasured"
  resource_group_name = azurerm_resource_group.main.name
  location            = "westeurope"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "home" {
  name                = "home"
  resource_group_name = azurerm_resource_group.main.name
  location            = "westeurope"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "government" {
  name                = "government"
  resource_group_name = azurerm_resource_group.main.name
  location            = "usgovvirginia"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "canada" {
  name                = "canada"
  resource_group_name = azurerm_resource_group.main.name
  location            = "canadacentral"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "japan" {
  name                = "japan"
  resource_group_name = azurerm_resource_group.main.name
  location            = "Japan East"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "korea" {
  name                = "korea"
  resource_group_name = azurerm_resource_group.main.name
  location            = "koreacentral"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "brazil" {
  name                = "brazil"
  resource_group_name = azurerm_resource_group.main.name
  location            = "brazilsouth"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "africa" {
  name                = "africa"
  resource_group_name = azurerm_resource_group.main.name
  location            = "southafricanorth"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "australia" {
  name                = "australia"
  resource_group_name = azurerm_resource_group.main.name
  location            = "australiaeast"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}
