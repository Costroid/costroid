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
  input = { hub = "AZFW_Hub", place = "westeurope", tier = "Standard" }
}

resource "azurerm_firewall" "kindless" {
  name                = "costroid-example-kindless"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = terraform_data.input.output.hub
  sku_tier            = "Standard"

  virtual_hub {
    virtual_hub_id  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualHubs/west"
    public_ip_count = 2
  }
}

resource "azurerm_firewall" "placeless" {
  name                = "costroid-example-placeless"
  location            = terraform_data.input.output.place
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = "AZFW_Hub"
  sku_tier            = "Basic"

  virtual_hub {
    virtual_hub_id  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualHubs/west"
    public_ip_count = 2
  }
}

resource "azurerm_firewall" "tierless" {
  name                = "costroid-example-tierless"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = "AZFW_Hub"
  sku_tier            = terraform_data.input.output.tier

  virtual_hub {
    virtual_hub_id  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualHubs/west"
    public_ip_count = 2
  }
}
