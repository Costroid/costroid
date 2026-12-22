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

resource "terraform_data" "known_later" {}

# The tier is not known until apply.
resource "azurerm_signalr_service" "tier" {
  name                = "tier-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = length(terraform_data.known_later.id) > 0 ? "Standard_S1" : "Free_F1"
    capacity = 1
  }
}

# The count is not known until apply.
resource "azurerm_web_pubsub" "count" {
  name                = "count"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard_S1"
  capacity            = length(terraform_data.known_later.id) > 0 ? 2 : 1
}

resource "azurerm_web_pubsub_socketio" "tier" {
  name                = "socket"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = length(terraform_data.known_later.id) > 0 ? "Standard_S1" : "Free_F1"
    capacity = 1
  }
}
