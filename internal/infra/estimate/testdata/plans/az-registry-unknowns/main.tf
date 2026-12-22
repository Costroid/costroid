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

# The tier is known after apply.
resource "azurerm_container_registry" "later" {
  name                = "examplelater"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = length(azurerm_virtual_network.seed.id) > 0 ? "Premium" : "Standard"
}

# Six replicas, one more than the estimate prices. The price list holds two of their regions.
resource "azurerm_container_registry" "wide" {
  name                = "examplewide"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Premium"
  georeplications {
    location                        = "France Central"
    global_endpoint_routing_enabled = true
  }
  georeplications {
    location                        = "Germany West Central"
    global_endpoint_routing_enabled = true
  }
  georeplications {
    location                        = "Italy North"
    global_endpoint_routing_enabled = true
  }
  georeplications {
    location                        = "North Europe"
    global_endpoint_routing_enabled = true
  }
  georeplications {
    location                        = "Sweden Central"
    global_endpoint_routing_enabled = true
  }
  georeplications {
    location                        = "UK South"
    global_endpoint_routing_enabled = true
  }
}

# Five replicas, the most the estimate prices.
resource "azurerm_container_registry" "five" {
  name                = "examplefive"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Premium"
  georeplications {
    location                        = "France Central"
    global_endpoint_routing_enabled = true
  }
  georeplications {
    location                        = "Germany West Central"
    global_endpoint_routing_enabled = true
  }
  georeplications {
    location                        = "Sweden Central"
    global_endpoint_routing_enabled = true
  }
  georeplications {
    location                        = "UK South"
    global_endpoint_routing_enabled = true
  }
  georeplications {
    location                        = "North Europe"
    global_endpoint_routing_enabled = true
  }
}

# A replica whose region is known after apply.
resource "azurerm_container_registry" "moving" {
  name                = "examplemoving"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Premium"
  georeplications {
    location                        = length(azurerm_virtual_network.seed.id) > 0 ? "North Europe" : "Italy North"
    global_endpoint_routing_enabled = true
  }
}
