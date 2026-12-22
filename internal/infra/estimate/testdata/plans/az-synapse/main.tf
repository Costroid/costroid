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

resource "azurerm_storage_account" "lake" {
  name                     = "examplelake"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
  is_hns_enabled           = true
}

resource "azurerm_storage_data_lake_gen2_filesystem" "main" {
  name               = "main"
  storage_account_id = azurerm_storage_account.lake.id
}

resource "azurerm_synapse_firewall_rule" "office" {
  name                 = "office"
  synapse_workspace_id = azurerm_synapse_workspace.main.id
  start_ip_address     = "203.0.113.1"
  end_ip_address       = "203.0.113.9"
}

resource "azurerm_synapse_workspace" "main" {
  name                                 = "example-main"
  resource_group_name                  = azurerm_resource_group.main.name
  location                             = azurerm_resource_group.main.location
  storage_data_lake_gen2_filesystem_id = azurerm_storage_data_lake_gen2_filesystem.main.id
  sql_administrator_login              = "sqladmin"
  sql_administrator_login_password     = "Example-password-1"

  identity {
    type = "SystemAssigned"
  }
}

# No usage stated.
resource "azurerm_synapse_workspace" "quiet" {
  name                                 = "example-quiet"
  resource_group_name                  = azurerm_resource_group.main.name
  location                             = azurerm_resource_group.main.location
  storage_data_lake_gen2_filesystem_id = azurerm_storage_data_lake_gen2_filesystem.main.id
  sql_administrator_login              = "sqladmin"
  sql_administrator_login_password     = "Example-password-1"

  identity {
    type = "SystemAssigned"
  }
}

# Its runtime runs in a network Azure manages.
resource "azurerm_synapse_workspace" "managed" {
  name                                 = "example-managed"
  resource_group_name                  = azurerm_resource_group.main.name
  location                             = azurerm_resource_group.main.location
  storage_data_lake_gen2_filesystem_id = azurerm_storage_data_lake_gen2_filesystem.main.id
  sql_administrator_login              = "sqladmin"
  sql_administrator_login_password     = "Example-password-1"
  managed_virtual_network_enabled      = true

  identity {
    type = "SystemAssigned"
  }
}

resource "azurerm_synapse_sql_pool" "small" {
  name                 = "small"
  synapse_workspace_id = azurerm_synapse_workspace.main.id
  sku_name             = "DW300c"
  storage_account_type = "GRS"
}

# Paused at night.
resource "azurerm_synapse_sql_pool" "nightly" {
  name                 = "nightly"
  synapse_workspace_id = azurerm_synapse_workspace.main.id
  sku_name             = "DW1000c"
  storage_account_type = "GRS"
}

resource "azurerm_synapse_spark_pool" "notebooks" {
  name                 = "notebooks"
  synapse_workspace_id = azurerm_synapse_workspace.main.id
  node_size_family     = "MemoryOptimized"
  node_size            = "Medium"
  spark_version        = "3.5"
  node_count           = 3
}

# No usage stated.
resource "azurerm_synapse_spark_pool" "idle" {
  name                 = "idle"
  synapse_workspace_id = azurerm_synapse_workspace.main.id
  node_size_family     = "MemoryOptimized"
  node_size            = "Small"
  spark_version        = "3.5"
  node_count           = 3
}

# Eighty vCores a node.
resource "azurerm_synapse_spark_pool" "isolated" {
  name                 = "isolated"
  synapse_workspace_id = azurerm_synapse_workspace.main.id
  node_size_family     = "MemoryOptimized"
  node_size            = "XXXLarge"
  spark_version        = "3.5"
  node_count           = 3
}

resource "azurerm_synapse_spark_pool" "gpu" {
  name                 = "gpu"
  synapse_workspace_id = azurerm_synapse_workspace.main.id
  node_size_family     = "HardwareAcceleratedGPU"
  node_size            = "Large"
  spark_version        = "3.5"
  node_count           = 3
}

# A family with no price on the page.
resource "azurerm_synapse_spark_pool" "fpga" {
  name                 = "fpga"
  synapse_workspace_id = azurerm_synapse_workspace.main.id
  node_size_family     = "HardwareAcceleratedFPGA"
  node_size            = "Large"
  spark_version        = "3.5"
  node_count           = 3
}

# A value the plan does not know until apply.
resource "terraform_data" "later" {
  input = "x"
}

resource "azurerm_synapse_sql_pool" "later" {
  name                 = "later"
  synapse_workspace_id = azurerm_synapse_workspace.main.id
  sku_name             = terraform_data.later.output
  storage_account_type = "GRS"
}
