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

# The setting keeps four units, whatever the namespace starts with.
resource "azurerm_servicebus_namespace" "payments" {
  name                         = "example-payments"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  sku                          = "Premium"
  capacity                     = 1
  premium_messaging_partitions = 1
}

resource "azurerm_monitor_autoscale_setting" "payments" {
  name                = "payments"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_servicebus_namespace.payments.id
  profile {
    name = "default"
    capacity {
      default = 4
      minimum = 4
      maximum = 8
    }
  }
}

# The usage file states the units of this one.
resource "azurerm_servicebus_namespace" "orders" {
  name                         = "example-orders"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  sku                          = "Premium"
  capacity                     = 1
  premium_messaging_partitions = 1
}

resource "azurerm_monitor_autoscale_setting" "orders" {
  name                = "orders"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_servicebus_namespace.orders.id
  profile {
    name = "default"
    capacity {
      default = 2
      minimum = 2
      maximum = 8
    }
  }
}

# Three units in the main location. The second one stays at the two of the SKU.
resource "azurerm_api_management" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "Premium_2"
  additional_location {
    location = "North Europe"
  }
}

resource "azurerm_monitor_autoscale_setting" "main" {
  name                = "main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_api_management.main.id
  profile {
    name = "default"
    capacity {
      default = 3
      minimum = 3
      maximum = 8
    }
  }
}

# A tier with one price for each unit.
resource "azurerm_api_management" "standard" {
  name                = "example-standard"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "Standard_1"
}

resource "azurerm_monitor_autoscale_setting" "standard" {
  name                = "standard"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_api_management.standard.id
  profile {
    name = "default"
    capacity {
      default = 2
      minimum = 2
      maximum = 8
    }
  }
}
