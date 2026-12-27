variable "location" {
  type = string
}

variable "resource_group_name" {
  type = string
}

variable "machines" {
  type = any
}

resource "azurerm_linux_virtual_machine" "this" {
  for_each = var.machines

  name                            = each.key
  location                        = var.location
  resource_group_name             = var.resource_group_name
  size                            = each.value.size
  network_interface_ids           = each.value.interfaces
  os_managed_disk_id              = try(each.value.os_managed_disk_id, null)
  admin_username                  = "azureuser"
  admin_password                  = "Invented-1234"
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
}
