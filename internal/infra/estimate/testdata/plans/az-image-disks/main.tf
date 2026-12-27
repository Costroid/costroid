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
  subscription = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers"
  nic          = "${local.subscription}/Microsoft.Network/networkInterfaces"
}

# Ubuntu's image has a disk of 30 GiB, and its size is written in capitals.
resource "azurerm_linux_virtual_machine" "ubuntu" {
  name                            = "ubuntu"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "STANDARD_D2S_V5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["${local.nic}/ubuntu"]

  os_disk {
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

# Windows Server's image has one of 127 GiB.
resource "azurerm_windows_virtual_machine" "windows" {
  name                  = "windows"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["${local.nic}/windows"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
  }

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter-azure-edition"
    version   = "latest"
  }
}

# An image for small disks. Microsoft does not state its size.
resource "azurerm_windows_virtual_machine" "small" {
  name                  = "small"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["${local.nic}/small"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
  }

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter-smalldisk"
    version   = "latest"
  }
}

# An image of one's own, whose size the plan does not tell.
resource "azurerm_linux_virtual_machine" "own" {
  name                            = "own"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_D2s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["${local.nic}/own"]
  source_image_id                 = "${local.subscription}/Microsoft.Compute/images/own"

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
  }
}

resource "azurerm_linux_virtual_machine_scale_set" "ubuntu" {
  name                            = "ubuntu"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  sku                             = "Standard_D2s_v5"
  instances                       = 2
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
  }

  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }

  network_interface {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = "${local.subscription}/Microsoft.Network/virtualNetworks/example/subnets/main"
    }
  }
}
