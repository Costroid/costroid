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
  subnet = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/apps"
}

variable "instances" {
  type    = number
  default = 4
}

resource "azurerm_resource_group" "later" {
  name     = "later"
  location = "westeurope"
}

# Spot VMs: their price is named and not counted.
resource "azurerm_linux_virtual_machine_scale_set" "batch" {
  name                = "batch"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard_D2s_v5"
  instances           = 3
  priority            = "Spot"
  eviction_policy     = "Delete"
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
    storage_account_type = "Standard_LRS"
    disk_size_gb         = 32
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

# A mix of sizes and a share of Spot: the compute is named, not priced.
resource "azurerm_orchestrated_virtual_machine_scale_set" "mixed" {
  name                        = "mixed"
  resource_group_name         = azurerm_resource_group.main.name
  location                    = azurerm_resource_group.main.location
  sku_name                    = "Mix"
  instances                   = 4
  platform_fault_domain_count = 1
  priority                    = "Spot"
  eviction_policy             = "Delete"

  sku_profile {
    allocation_strategy = "LowestPrice"
    virtual_machine_size {
      name = "Standard_D2s_v5"
    }
    virtual_machine_size {
      name = "Standard_D4s_v5"
    }
  }

  priority_mix {
    base_regular_count            = 1
    regular_percentage_above_base = 50
  }

  os_profile {
    linux_configuration {
      admin_username                  = "ops"
      admin_password                  = "Invented-Password-1"
      disable_password_authentication = false
    }
  }

  source_image_reference {
    publisher = "Canonical"
    offer     = "ubuntu-24_04-lts"
    sku       = "server"
    version   = "latest"
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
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

# The count is not known until apply.
resource "azurerm_linux_virtual_machine_scale_set" "later" {
  name                = "later"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard_D2s_v5"
  instances           = var.instances + length(substr(azurerm_resource_group.later.id, 0, 0))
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
    storage_account_type = "Premium_LRS"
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

# An autoscale setting whose target the plan does not resolve to one
# scale set: the scale set's own count stands, and says so.
resource "azurerm_linux_virtual_machine_scale_set" "scaled" {
  name                = "scaled"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard_D2s_v5"
  instances           = 2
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
    storage_account_type = "Premium_LRS"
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

resource "azurerm_monitor_autoscale_setting" "scaled" {
  name                = "scaled"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = "${azurerm_linux_virtual_machine_scale_set.scaled.id}${substr(azurerm_resource_group.later.id, 0, 0)}"

  profile {
    name = "default"
    capacity {
      default = 2
      minimum = 2
      maximum = 6
    }
  }
}
