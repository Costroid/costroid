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

# High availability bills compute and storage twice, and Burstable sizes
# cannot have it: a General Purpose server, whose compute Azure prices per
# vCore, so its storage is priced twice and its compute is named. Its
# configured IOPS reserve 72 more, which are billed.
resource "azurerm_mysql_flexible_server" "shop" {
  name                   = "shop-mysql"
  location               = azurerm_resource_group.main.location
  resource_group_name    = azurerm_resource_group.main.name
  sku_name               = "GP_Standard_D2ds_v4"
  version                = "8.0.21"
  administrator_login    = "ops"
  administrator_password = "Invented-Password-1"
  zone                   = "1"

  storage {
    size_gb = 64
    iops    = 500
  }

  high_availability {
    mode                      = "ZoneRedundant"
    standby_availability_zone = "2"
  }
}

# A Burstable server with autoscale IOPS and geo-redundant backup.
resource "azurerm_mysql_flexible_server" "cache" {
  name                         = "cache-mysql"
  location                     = azurerm_resource_group.main.location
  resource_group_name          = azurerm_resource_group.main.name
  sku_name                     = "B_Standard_B2ms"
  version                      = "8.0.21"
  administrator_login          = "ops"
  administrator_password       = "Invented-Password-1"
  zone                         = "1"
  geo_redundant_backup_enabled = true

  storage {
    size_gb            = 64
    io_scaling_enabled = true
  }
}
