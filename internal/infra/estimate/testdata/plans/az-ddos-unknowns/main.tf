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

resource "terraform_data" "later" {
  input = "westeurope"
}

resource "azurerm_network_ddos_protection_plan" "place" {
  name                = "place"
  location            = terraform_data.later.output
  resource_group_name = azurerm_resource_group.main.name
}

# Its mode is not known until the apply.
resource "azurerm_public_ip" "mode" {
  name                 = "mode"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  allocation_method    = "Static"
  ddos_protection_mode = terraform_data.later.output
}
