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

resource "azurerm_mssql_server" "main" {
  name                         = "costroid-sql"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  version                      = "12.0"
  administrator_login          = "ops"
  administrator_login_password = "Invented-Password-1"
}

# General Purpose with Azure Hybrid Benefit: the compute is priced without
# the SQL Server licence, which the customer brings, and the storage is priced.
resource "azurerm_mssql_database" "orders" {
  name         = "orders"
  server_id    = azurerm_mssql_server.main.id
  sku_name     = "GP_Gen5_2"
  max_size_gb  = 100
  license_type = "BasePrice"
}

resource "azurerm_mssql_database" "ledger" {
  name           = "ledger"
  server_id      = azurerm_mssql_server.main.id
  sku_name       = "BC_Gen5_4"
  max_size_gb    = 250
  zone_redundant = true
  license_type   = "LicenseIncluded"
}

# Zone-redundant General Purpose pays for its zone redundancy beside its compute.
resource "azurerm_mssql_database" "catalog" {
  name                 = "catalog"
  server_id            = azurerm_mssql_server.main.id
  sku_name             = "GP_Gen5_4"
  max_size_gb          = 64
  zone_redundant       = true
  license_type         = "LicenseIncluded"
  storage_account_type = "Zone"

  long_term_retention_policy {
    weekly_retention = "P4W"
  }
}

resource "azurerm_mssql_database" "events" {
  name               = "events"
  server_id          = azurerm_mssql_server.main.id
  sku_name           = "HS_Gen5_2"
  read_replica_count = 1
  license_type       = "LicenseIncluded"
}

# Serverless with auto-pause off: at least its minimum vCores all month.
resource "azurerm_mssql_database" "reports" {
  name                        = "reports"
  server_id                   = azurerm_mssql_server.main.id
  sku_name                    = "GP_S_Gen5_2"
  min_capacity                = 0.5
  auto_pause_delay_in_minutes = -1
  max_size_gb                 = 32
  zone_redundant              = true
}

# S3 with 500 GB: 250 GB past what S3 includes.
resource "azurerm_mssql_database" "archive" {
  name        = "archive"
  server_id   = azurerm_mssql_server.main.id
  sku_name    = "S3"
  max_size_gb = 500
}

resource "azurerm_mssql_elasticpool" "tenants" {
  name                = "tenants"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  server_name         = azurerm_mssql_server.main.name
  max_size_gb         = 256
  license_type        = "LicenseIncluded"
  zone_redundant      = true

  sku {
    name     = "GP_Gen5"
    tier     = "GeneralPurpose"
    family   = "Gen5"
    capacity = 4
  }

  per_database_settings {
    min_capacity = 0
    max_capacity = 4
  }
}

# Two databases in the pool pay nothing of their own.
resource "azurerm_mssql_database" "tenant" {
  count           = 2
  name            = "tenant-${count.index}"
  server_id       = azurerm_mssql_server.main.id
  elastic_pool_id = azurerm_mssql_elasticpool.tenants.id
}

resource "azurerm_mssql_elasticpool" "shared" {
  name                = "shared"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  server_name         = azurerm_mssql_server.main.name
  max_size_gb         = 100

  sku {
    name     = "StandardPool"
    tier     = "Standard"
    capacity = 100
  }

  per_database_settings {
    min_capacity = 0
    max_capacity = 100
  }
}

# Hyperscale pays each replica. A Business Critical pool pays nothing more
# for zone redundancy.
resource "azurerm_mssql_elasticpool" "hyperscale" {
  name                            = "hyperscale"
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  server_name                     = azurerm_mssql_server.main.name
  high_availability_replica_count = 2

  sku {
    name     = "HS_Gen5"
    tier     = "Hyperscale"
    family   = "Gen5"
    capacity = 4
  }

  per_database_settings {
    min_capacity = 0
    max_capacity = 4
  }
}

resource "azurerm_mssql_elasticpool" "critical" {
  name                = "critical"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  server_name         = azurerm_mssql_server.main.name
  max_size_gb         = 100
  license_type        = "BasePrice"
  zone_redundant      = true

  sku {
    name     = "BC_Gen5"
    tier     = "BusinessCritical"
    family   = "Gen5"
    capacity = 4
  }

  per_database_settings {
    min_capacity = 0
    max_capacity = 4
  }
}

# One General Purpose pool in one zone.
resource "azurerm_mssql_elasticpool" "single_zone" {
  name                = "single-zone"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  server_name         = azurerm_mssql_server.main.name
  max_size_gb         = 50

  sku {
    name     = "GP_Gen5"
    tier     = "GeneralPurpose"
    family   = "Gen5"
    capacity = 4
  }

  per_database_settings {
    min_capacity = 0
    max_capacity = 4
  }
}
