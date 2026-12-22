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

resource "azurerm_mssql_managed_instance" "main" {
  name                         = "example-main"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "GP_Gen5"
  vcores                       = 8
  storage_size_in_gb           = 256
}

resource "azurerm_mssql_managed_instance" "own" {
  name                         = "example-own"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "BasePrice"
  sku_name                     = "GP_Gen5"
  vcores                       = 4
  storage_size_in_gb           = 64
  storage_account_type         = "LRS"
}

resource "azurerm_mssql_managed_instance" "critical" {
  name                         = "example-critical"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "BC_Gen5"
  vcores                       = 16
  storage_size_in_gb           = 512
  zone_redundant_enabled       = true
  storage_account_type         = "GZRS"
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
  storage_size_in_gb           = 128
  zone_redundant_enabled       = true
  storage_account_type         = "ZRS"
}

resource "azurerm_mssql_managed_instance" "fast" {
  name                         = "example-fast"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "GP_Gen8IM"
  vcores                       = 8
  storage_size_in_gb           = 64
  zone_redundant_enabled       = true
  storage_account_type         = "ZRS"
}

resource "azurerm_mssql_managed_instance" "memory" {
  name                         = "example-memory"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "BC_Gen8IH"
  vcores                       = 4
  storage_size_in_gb           = 64
}

# 6,400 IOPS, of which its 1,024 GB bring 3,072.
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
  storage_size_in_gb           = 1024
  general_purpose_v2_enabled   = true
  storage_iops                 = 6400
}

# It has the 300 every instance has, and no more.
resource "azurerm_mssql_managed_instance" "next_small" {
  name                         = "example-next-small"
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
  storage_iops                 = 300
}

# 400 IOPS, 100 more than the least.
resource "azurerm_mssql_managed_instance" "next_some" {
  name                         = "example-next-some"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "GP_Gen5"
  vcores                       = 4
  storage_size_in_gb           = 96
  general_purpose_v2_enabled   = true
  storage_iops                 = 400
}

resource "azurerm_mssql_managed_instance" "standby" {
  name                         = "example-standby"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = "North Europe"
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "GP_Gen5"
  vcores                       = 4
  storage_size_in_gb           = 32
  hybrid_secondary_usage       = "Passive"
}

resource "azurerm_mssql_managed_instance" "nights" {
  name                         = "example-nights"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "GP_Gen5"
  vcores                       = 4
  storage_size_in_gb           = 32
}

resource "azurerm_mssql_managed_instance_start_stop_schedule" "nights" {
  managed_instance_id = azurerm_mssql_managed_instance.nights.id

  schedule {
    start_day  = "Monday"
    start_time = "08:00"
    stop_day   = "Friday"
    stop_time  = "18:00"
  }
}

resource "azurerm_mssql_managed_database" "orders" {
  name                = "orders"
  managed_instance_id = azurerm_mssql_managed_instance.main.id
}

resource "azurerm_mssql_managed_instance" "old" {
  name                         = "example-old"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  administrator_login          = "example"
  administrator_login_password = "Invented-0nly-For-A-Plan"
  subnet_id                    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/sql"
  license_type                 = "LicenseIncluded"
  sku_name                     = "GP_Gen4"
  vcores                       = 8
  storage_size_in_gb           = 32
}
