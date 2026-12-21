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

resource "azurerm_resource_group" "later" {
  name     = "later"
  location = "westeurope"
}

locals {
  nic    = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces"
  subnet = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/apps"
}

# The usage file does not say what the VM sends: the price of a GB is named.
resource "azurerm_windows_virtual_machine" "office" {
  name                  = "office"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["${local.nic}/office"]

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

# The region is not known until apply, so nothing has a price, whatever the
# usage file says.
resource "azurerm_service_plan" "placed_later" {
  name                = "placed-later"
  resource_group_name = azurerm_resource_group.main.name
  location            = "West Europe${substr(azurerm_resource_group.later.id, 0, 0)}"
  os_type             = "Linux"
  sku_name            = "P1v3"
}

# The number of VMs is not known until apply. The data out is given for the
# whole scale set, so it is priced all the same.
resource "azurerm_linux_virtual_machine_scale_set" "counted_later" {
  name                = "counted-later"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard_D2s_v5"
  instances           = length(azurerm_resource_group.later.id)
  admin_username      = "ops"

  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false

  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 64
  }

  network_interface {
    name    = "nic"
    primary = true
    ip_configuration {
      name      = "internal"
      primary   = true
      subnet_id = local.subnet
    }
  }
}
