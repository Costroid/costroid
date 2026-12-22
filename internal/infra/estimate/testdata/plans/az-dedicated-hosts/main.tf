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

resource "azurerm_dedicated_host_group" "main" {
  name                        = "hosts"
  location                    = azurerm_resource_group.main.location
  resource_group_name         = azurerm_resource_group.main.name
  platform_fault_domain_count = 1
}

# A host the price list calls Ddsv5_Type1.
resource "azurerm_dedicated_host" "general" {
  name                    = "general"
  location                = azurerm_resource_group.main.location
  dedicated_host_group_id = azurerm_dedicated_host_group.main.id
  sku_name                = "DDSv5-Type1"
  platform_fault_domain   = 0
}

# The price list has a Low Priority and a Spot price of this SKU beside its own.
resource "azurerm_dedicated_host" "fast" {
  name                    = "fast"
  location                = azurerm_resource_group.main.location
  dedicated_host_group_id = azurerm_dedicated_host_group.main.id
  sku_name                = "FXmds-Type1"
  platform_fault_domain   = 0
}

# The price list writes this SKU with spaces.
resource "azurerm_dedicated_host" "secret" {
  name                    = "secret"
  location                = azurerm_resource_group.main.location
  dedicated_host_group_id = azurerm_dedicated_host_group.main.id
  sku_name                = "DCSv2-Type1"
  platform_fault_domain   = 0
}

# The price list has no host of this SKU in any region.
resource "azurerm_dedicated_host" "old" {
  name                    = "old"
  location                = azurerm_resource_group.main.location
  dedicated_host_group_id = azurerm_dedicated_host_group.main.id
  sku_name                = "DSv3-Type1"
  platform_fault_domain   = 0
}

# The price list has no host of this SKU in North Europe.
resource "azurerm_dedicated_host" "north" {
  name                    = "north"
  location                = "North Europe"
  dedicated_host_group_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/hostGroups/north"
  sku_name                = "FXmds-Type1"
  platform_fault_domain   = 0
}

resource "terraform_data" "sku" {
  input = "ESv5-Type1"
}

# Its SKU waits for the apply.
resource "azurerm_dedicated_host" "later" {
  name                    = "later"
  location                = azurerm_resource_group.main.location
  dedicated_host_group_id = azurerm_dedicated_host_group.main.id
  sku_name                = terraform_data.sku.output
  platform_fault_domain   = 0
}
