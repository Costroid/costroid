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

# A replica in a second region.
resource "azurerm_app_configuration" "standard" {
  name                = "standard"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "standard"

  replica {
    name     = "north"
    location = "North Europe"
  }
}

# The price of a Premium store holds one of its two replicas.
resource "azurerm_app_configuration" "premium" {
  name                = "premium"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "premium"

  replica {
    name     = "first"
    location = "North Europe"
  }

  replica {
    name     = "second"
    location = "North Europe"
  }
}

# One replica is part of the price.
resource "azurerm_app_configuration" "single" {
  name                = "single"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "premium"

  replica {
    name     = "only"
    location = "North Europe"
  }
}

resource "azurerm_app_configuration" "developer" {
  name                = "developer"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "developer"
}

# The provider's default is the Free tier.
resource "azurerm_app_configuration" "free" {
  name                = "free-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
}

resource "azurerm_app_configuration_key" "greeting" {
  configuration_store_id = azurerm_app_configuration.standard.id
  key                    = "greeting"
  value                  = "hello"
}

resource "azurerm_app_configuration_feature" "dark" {
  configuration_store_id = azurerm_app_configuration.standard.id
  name                   = "dark"
  enabled                = true
}
