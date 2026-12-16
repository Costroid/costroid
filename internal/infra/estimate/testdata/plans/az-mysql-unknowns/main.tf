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

# General Purpose is priced per vCore only; pre-provisioned IOPS.
resource "azurerm_mysql_flexible_server" "erp" {
  name                         = "erp-mysql"
  location                     = azurerm_resource_group.main.location
  resource_group_name          = azurerm_resource_group.main.name
  sku_name                     = "GP_Standard_D4ads_v5"
  version                      = "8.0.21"
  geo_redundant_backup_enabled = true
  administrator_login          = "ops"
  administrator_password       = "Invented-Password-1"
  zone                         = "1"

  storage {
    size_gb = 100
    iops    = 1000
  }
}
