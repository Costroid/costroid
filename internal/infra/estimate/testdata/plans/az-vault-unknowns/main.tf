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
resource "azurerm_key_vault" "later" {
  name                       = "example-later"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  tenant_id                  = "00000000-0000-0000-0000-000000000000"
  sku_name                   = length(azurerm_virtual_network.seed.id) > 0 ? "premium" : "standard"
  rbac_authorization_enabled = true
}

# The vault is not in the plan, so its region is not known.
resource "azurerm_key_vault_key" "elsewhere" {
  name         = "elsewhere"
  key_vault_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.KeyVault/vaults/shared"
  key_type     = "RSA-HSM"
  key_size     = 2048
  key_opts     = ["sign", "verify"]
}

# The size is known after apply.
resource "azurerm_key_vault_key" "sized" {
  name         = "sized"
  key_vault_id = azurerm_key_vault.later.id
  key_type     = "RSA-HSM"
  key_size     = length(azurerm_virtual_network.seed.id) > 0 ? 2048 : 4096
  key_opts     = ["sign", "verify"]
}
