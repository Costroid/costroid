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

resource "terraform_data" "input" {
  input = { place = "westeurope", tier = "Basic" }
}

resource "azurerm_logic_app_workflow" "placeless" {
  name                = "placeless"
  location            = terraform_data.input.output.place
  resource_group_name = azurerm_resource_group.main.name
}

resource "azurerm_service_plan" "flows" {
  name                = "flows"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Windows"
  sku_name            = "WS1"
}

resource "azurerm_logic_app_standard" "billing" {
  name                       = "costroid-example-billing"
  location                   = azurerm_resource_group.main.location
  resource_group_name        = azurerm_resource_group.main.name
  app_service_plan_id        = azurerm_service_plan.flows.id
  storage_account_name       = "costroidexample"
  storage_account_access_key = "aW52ZW50ZWQ="
}

resource "azurerm_logic_app_integration_account" "later" {
  name                = "later"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = terraform_data.input.output.tier
}

resource "azurerm_logic_app_integration_account" "placeless" {
  name                = "placeless"
  location            = terraform_data.input.output.place
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = "Basic"
}
