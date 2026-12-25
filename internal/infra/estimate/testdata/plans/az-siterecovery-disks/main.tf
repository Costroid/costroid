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

resource "azurerm_resource_group" "copy" {
  name     = "example-copy"
  location = "North Europe"
}

resource "azurerm_recovery_services_vault" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.copy.name
  location            = azurerm_resource_group.copy.location
  sku                 = "Standard"
}

resource "azurerm_site_recovery_fabric" "west" {
  name                = "west"
  resource_group_name = azurerm_resource_group.copy.name
  recovery_vault_name = azurerm_recovery_services_vault.main.name
  location            = azurerm_resource_group.main.location
}

resource "azurerm_site_recovery_fabric" "north" {
  name                = "north"
  resource_group_name = azurerm_resource_group.copy.name
  recovery_vault_name = azurerm_recovery_services_vault.main.name
  location            = azurerm_resource_group.copy.location
}

resource "azurerm_linux_virtual_machine" "app" {
  name                            = "app"
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  size                            = "Standard_D2s_v5"
  admin_username                  = "example"
  disable_password_authentication = false
  admin_password                  = "Invented-only-0"
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/app"]
  os_disk {
    name                 = "app-system"
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 64
  }
  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }
}

resource "azurerm_managed_disk" "data" {
  name                 = "app-data"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = 512
}

resource "azurerm_managed_disk" "logs" {
  name                 = "app-logs"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = 1024
}

# Each disk of the VM is copied, and each copy is of one type.
resource "azurerm_site_recovery_replicated_vm" "app" {
  name                                      = "app"
  resource_group_name                       = azurerm_resource_group.copy.name
  recovery_vault_name                       = azurerm_recovery_services_vault.main.name
  source_recovery_fabric_name               = azurerm_site_recovery_fabric.west.name
  source_vm_id                              = azurerm_linux_virtual_machine.app.id
  recovery_replication_policy_id            = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example-copy/providers/Microsoft.RecoveryServices/vaults/example-main/replicationPolicies/daily"
  source_recovery_protection_container_name = "west"
  target_resource_group_id                  = azurerm_resource_group.copy.id
  target_recovery_fabric_id                 = azurerm_site_recovery_fabric.north.id
  target_recovery_protection_container_id   = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example-copy/providers/Microsoft.RecoveryServices/vaults/example-main/replicationFabrics/north/replicationProtectionContainers/north"

  managed_disk {
    disk_id                    = azurerm_linux_virtual_machine.app.os_disk[0].id
    staging_storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplestaging"
    target_resource_group_id   = azurerm_resource_group.copy.id
    target_disk_type           = "Premium_LRS"
    target_replica_disk_type   = "StandardSSD_LRS"
  }
  managed_disk {
    disk_id                    = azurerm_managed_disk.data.id
    staging_storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplestaging"
    target_resource_group_id   = azurerm_resource_group.copy.id
    target_disk_type           = "Premium_LRS"
    target_replica_disk_type   = "StandardSSD_LRS"
  }
  managed_disk {
    disk_id                    = azurerm_managed_disk.logs.id
    staging_storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplestaging"
    target_resource_group_id   = azurerm_resource_group.copy.id
    target_disk_type           = "Premium_LRS"
    target_replica_disk_type   = "StandardSSD_LRS"
  }
}

# The image sets the size of the system disk, which no plan states.
resource "azurerm_linux_virtual_machine" "web" {
  name                            = "web"
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  size                            = "Standard_D2s_v5"
  admin_username                  = "example"
  disable_password_authentication = false
  admin_password                  = "Invented-only-0"
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/web"]
  os_disk {
    name                 = "web-system"
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
  }
  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }
}

resource "azurerm_site_recovery_replicated_vm" "web" {
  name                                      = "web"
  resource_group_name                       = azurerm_resource_group.copy.name
  recovery_vault_name                       = azurerm_recovery_services_vault.main.name
  source_recovery_fabric_name               = azurerm_site_recovery_fabric.west.name
  source_vm_id                              = azurerm_linux_virtual_machine.web.id
  recovery_replication_policy_id            = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example-copy/providers/Microsoft.RecoveryServices/vaults/example-main/replicationPolicies/daily"
  source_recovery_protection_container_name = "west"
  target_resource_group_id                  = azurerm_resource_group.copy.id
  target_recovery_fabric_id                 = azurerm_site_recovery_fabric.north.id
  target_recovery_protection_container_id   = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example-copy/providers/Microsoft.RecoveryServices/vaults/example-main/replicationFabrics/north/replicationProtectionContainers/north"

  managed_disk {
    disk_id                    = azurerm_linux_virtual_machine.web.os_disk[0].id
    staging_storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplestaging"
    target_resource_group_id   = azurerm_resource_group.copy.id
    target_disk_type           = "Premium_LRS"
    target_replica_disk_type   = "Premium_LRS"
  }
}

resource "azurerm_managed_disk" "tables" {
  name                 = "db-tables"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = 256
}

resource "azurerm_managed_disk" "backups" {
  name                 = "db-backups"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = 2048
}

# The plan lists the two types and the two disks, and not which belong together.
resource "azurerm_site_recovery_replicated_vm" "db" {
  name                                      = "db"
  resource_group_name                       = azurerm_resource_group.copy.name
  recovery_vault_name                       = azurerm_recovery_services_vault.main.name
  source_recovery_fabric_name               = azurerm_site_recovery_fabric.west.name
  source_vm_id                              = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/db"
  recovery_replication_policy_id            = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example-copy/providers/Microsoft.RecoveryServices/vaults/example-main/replicationPolicies/daily"
  source_recovery_protection_container_name = "west"
  target_resource_group_id                  = azurerm_resource_group.copy.id
  target_recovery_fabric_id                 = azurerm_site_recovery_fabric.north.id
  target_recovery_protection_container_id   = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example-copy/providers/Microsoft.RecoveryServices/vaults/example-main/replicationFabrics/north/replicationProtectionContainers/north"

  managed_disk {
    disk_id                    = azurerm_managed_disk.tables.id
    staging_storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplestaging"
    target_resource_group_id   = azurerm_resource_group.copy.id
    target_disk_type           = "Premium_LRS"
    target_replica_disk_type   = "Premium_LRS"
  }
  managed_disk {
    disk_id                    = azurerm_managed_disk.backups.id
    staging_storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplestaging"
    target_resource_group_id   = azurerm_resource_group.copy.id
    target_disk_type           = "Premium_LRS"
    target_replica_disk_type   = "Standard_LRS"
  }
}
