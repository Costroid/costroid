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

# The base charge of the Standard tier is the subscription's, so one of the
# two namespaces carries it.
resource "azurerm_servicebus_namespace" "billing" {
  name                = "costroid-example-billing"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard"
}

resource "azurerm_servicebus_namespace" "orders" {
  name                = "costroid-example-orders"
  location            = "North Europe"
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard"
}

resource "azurerm_servicebus_topic" "orders" {
  name         = "orders"
  namespace_id = azurerm_servicebus_namespace.orders.id
}

# Charged by the operation alone. It is before the others in address order.
resource "azurerm_servicebus_namespace" "alerts" {
  name                = "costroid-example-alerts"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Basic"
}

# Four units, two in each partition.
resource "azurerm_servicebus_namespace" "payments" {
  name                         = "costroid-example-payments"
  location                     = azurerm_resource_group.main.location
  resource_group_name          = azurerm_resource_group.main.name
  sku                          = "Premium"
  capacity                     = 4
  premium_messaging_partitions = 2
}

resource "azurerm_servicebus_namespace" "quiet" {
  name                = "costroid-example-quiet"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard"
}
