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

resource "azurerm_resource_group" "later" {
  name     = "later"
  location = "westeurope"
}

# A Spot VM: its price is named and not counted.
resource "azurerm_linux_virtual_machine" "batch" {
  name                  = "batch"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  priority              = "Spot"
  eviction_policy       = "Deallocate"
  admin_username        = "ops"
  network_interface_ids = ["${local.nic}/batch"]

  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false

  # No size: the image decides it.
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

# The size comes from another resource and is not known until apply; the
# machine can take Ultra Disks.
resource "azurerm_linux_virtual_machine" "sized_later" {
  name                  = "sized-later"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2ds_v5${substr(azurerm_resource_group.later.id, 0, 0)}"
  zone                  = "1"
  admin_username        = "ops"
  network_interface_ids = ["${local.nic}/sized-later"]

  additional_capabilities {
    ultra_ssd_enabled = true
  }

  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false

  # An ephemeral OS disk is not a managed disk. It needs a size with a
  # local disk, as D2ds v5 has.
  os_disk {
    caching              = "ReadOnly"
    storage_account_type = "Standard_LRS"
    diff_disk_settings {
      option = "Local"
    }
  }

  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }
}

# A size the price list does not sell.
resource "azurerm_linux_virtual_machine" "unsold" {
  name                  = "unsold"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v9"
  admin_username        = "ops"
  network_interface_ids = ["${local.nic}/unsold"]

  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 64
  }

  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }
}
