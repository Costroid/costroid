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

# An HDD of 40 GiB is an S6; its transactions come from the usage file.
resource "azurerm_managed_disk" "archive" {
  name                 = "archive"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "Standard_LRS"
  create_option        = "Empty"
  disk_size_gb         = 40
}

# A zone-redundant Standard SSD of 200 GiB is an E15 ZRS.
resource "azurerm_managed_disk" "logs" {
  name                 = "logs"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "StandardSSD_ZRS"
  create_option        = "Empty"
  disk_size_gb         = 200
}

# A Premium SSD of 1,000 GiB is a P30, with on-demand bursting.
resource "azurerm_managed_disk" "database" {
  name                       = "database"
  location                   = azurerm_resource_group.main.location
  resource_group_name        = azurerm_resource_group.main.name
  storage_account_type       = "Premium_LRS"
  create_option              = "Empty"
  disk_size_gb               = 1000
  on_demand_bursting_enabled = true
}

# A Premium SSD of 500 GiB set to the performance of a P40 is priced as one.
resource "azurerm_managed_disk" "fast" {
  name                 = "fast"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = 500
  tier                 = "P40"
}

# Premium SSD v2 above its free 3,000 IOPS and 125 MB/s.
resource "azurerm_managed_disk" "v2" {
  name                 = "v2"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "PremiumV2_LRS"
  create_option        = "Empty"
  disk_size_gb         = 512
  disk_iops_read_write = 6000
  disk_mbps_read_write = 300
  zone                 = "1"
}

resource "azurerm_managed_disk" "ultra" {
  name                 = "ultra"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "UltraSSD_LRS"
  create_option        = "Empty"
  disk_size_gb         = 256
  disk_iops_read_write = 5000
  disk_mbps_read_write = 200
  zone                 = "1"
}

# A Premium SSD in North Europe, written as its armRegionName.
resource "azurerm_managed_disk" "replica" {
  name                 = "replica"
  location             = "northeurope"
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "Premium_ZRS"
  create_option        = "Empty"
  disk_size_gb         = 64
}

# Two Premium SSDs of a machine in zone 1. The first asks for no host caching,
# as Premium SSD v2 has none.
resource "azurerm_managed_disk" "journal" {
  for_each             = { journal = 128, tables = 1024 }
  name                 = each.key
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = each.value
  zone                 = "1"
}

resource "azurerm_virtual_machine_data_disk_attachment" "journal" {
  for_each           = { journal = "None", tables = "ReadOnly" }
  managed_disk_id    = azurerm_managed_disk.journal[each.key].id
  virtual_machine_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/database"
  lun                = 0
  caching            = each.value
}
