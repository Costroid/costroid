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

locals {
  nic = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces"
}

resource "azurerm_linux_virtual_machine" "api" {
  name                  = "api"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D4s_v5"
  admin_username        = "ops"
  network_interface_ids = ["${local.nic}/api"]

  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false

  # A Standard SSD of 30 GiB is an E4; its transactions come from usage.
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 30
  }

  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }
}

# Windows at the Windows price.
resource "azurerm_windows_virtual_machine" "reports" {
  name                  = "reports"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_E4s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["${local.nic}/reports"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter-azure-edition"
    version   = "latest"
  }
}

# Windows with Azure Hybrid Benefit: the price of the same size without
# Windows. The machine is in North Europe, written as its display name.
resource "azurerm_windows_virtual_machine" "licensed" {
  name                  = "licensed"
  location              = "North Europe"
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  license_type          = "Windows_Server"
  network_interface_ids = ["${local.nic}/licensed"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 127
  }

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter-azure-edition"
    version   = "latest"
  }
}

# The older type, Linux, with a Standard HDD OS disk of 32 GiB.
resource "azurerm_virtual_machine" "legacy" {
  name                  = "legacy"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  vm_size               = "Standard_B2s"
  network_interface_ids = ["${local.nic}/legacy"]

  storage_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }

  storage_os_disk {
    name              = "legacy-os"
    caching           = "ReadWrite"
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
    disk_size_gb      = 32
  }

  os_profile {
    computer_name  = "legacy"
    admin_username = "ops"
    admin_password = "Invented-Password-1"
  }

  os_profile_linux_config {
    disable_password_authentication = false
  }
}

# Red Hat's image may bill its software by the hour: named.
resource "azurerm_linux_virtual_machine" "rhel" {
  name                            = "rhel"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_D2s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["${local.nic}/rhel"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 64
  }

  source_image_reference {
    publisher = "RedHat"
    offer     = "RHEL"
    sku       = "9-lvm-gen2"
    version   = "latest"
  }
}

# The same image with the customer's own Red Hat subscription: no charge
# to name.
resource "azurerm_linux_virtual_machine" "rhel_byos" {
  name                            = "rhel-byos"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_D2s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  license_type                    = "RHEL_BYOS"
  network_interface_ids           = ["${local.nic}/rhel-byos"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 64
  }

  source_image_reference {
    publisher = "RedHat"
    offer     = "RHEL"
    sku       = "9-lvm-gen2"
    version   = "latest"
  }
}

# Windows 11 with the customer's own licence: the price of the same size
# without Windows.
resource "azurerm_windows_virtual_machine" "desktop" {
  name                  = "desktop"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  license_type          = "Windows_Client"
  network_interface_ids = ["${local.nic}/desktop"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "MicrosoftWindowsDesktop"
    offer     = "windows-11"
    sku       = "win11-24h2-ent"
    version   = "latest"
  }
}
