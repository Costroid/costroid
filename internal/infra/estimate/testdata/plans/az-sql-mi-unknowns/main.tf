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

resource "terraform_data" "later" {}

locals {
  # Known only once the apply runs.
  later = terraform_data.later.id
}

resource "azurerm_mssql_managed_instance" "sku" {
  name                         = "example-sku"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = local.later
  vcores                       = 4
  storage_size_in_gb           = 32
}

resource "azurerm_mssql_managed_instance" "size" {
  name                         = "example-size"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "GP_Gen5"
  vcores                       = local.later == "x" ? 4 : 8
  storage_size_in_gb           = local.later == "x" ? 32 : 64
}

resource "azurerm_mssql_managed_instance" "licence" {
  name                         = "example-licence"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = local.later
  sku_name                     = "GP_Gen5"
  vcores                       = 4
  storage_size_in_gb           = 32
  hybrid_secondary_usage       = local.later
}

resource "azurerm_mssql_managed_instance" "next" {
  name                         = "example-next"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "GP_Gen5"
  vcores                       = 4
  storage_size_in_gb           = 64
  general_purpose_v2_enabled   = true
  storage_iops                 = local.later == "x" ? 300 : 900
}

resource "azurerm_mssql_managed_instance" "zones" {
  name                         = "example-zones"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "GP_Gen5"
  vcores                       = 4
  storage_size_in_gb           = 64
  zone_redundant_enabled       = local.later == "x"
  storage_account_type         = local.later
}

resource "azurerm_mssql_managed_instance" "place" {
  name                         = "example-place"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = local.later
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "GP_Gen5"
  vcores                       = 4
  storage_size_in_gb           = 32
}
