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

# Windows with Azure Hybrid Benefit and two data disks on each VM.
resource "azurerm_windows_virtual_machine_scale_set" "app" {
  name                 = "app"
  computer_name_prefix = "app"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  sku                  = "Standard_D4s_v5"
  instances            = 3
  admin_username       = "ops"
  admin_password       = "Invented-Password-1"
  license_type         = "Windows_Server"

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter-azure-edition"
    version   = "latest"
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  data_disk {
    lun                  = 0
    caching              = "ReadOnly"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 256
  }

  data_disk {
    lun                  = 1
    caching              = "None"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 512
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

# An autoscale setting keeps at least 3 VMs; the scale set states 1.
resource "azurerm_linux_virtual_machine_scale_set" "workers" {
  name                = "workers"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard_D2s_v5"
  instances           = 1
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

resource "azurerm_monitor_autoscale_setting" "workers" {
  name                = "workers"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_linux_virtual_machine_scale_set.workers.id

  profile {
    name = "default"
    capacity {
      default = 3
      minimum = 3
      maximum = 10
    }
  }
}

# An orchestrated scale set of one size that can take Ultra Disks and has
# none: the reservation charge for each vCPU of each VM. Each VM takes a
# Standard public IP of its own.
resource "azurerm_orchestrated_virtual_machine_scale_set" "jobs" {
  name                        = "jobs"
  resource_group_name         = azurerm_resource_group.main.name
  location                    = azurerm_resource_group.main.location
  sku_name                    = "Standard_D4s_v5"
  instances                   = 2
  platform_fault_domain_count = 1
  zones                       = ["1"]

  additional_capabilities {
    ultra_ssd_enabled = true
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

      public_ip_address {
        name     = "jobs"
        sku_name = "Standard_Regional"
      }
    }
  }
}

# An ephemeral OS disk is kept on the VM's own storage. Each VM takes a
# public IP of its own, whose SKU a scale set of this type does not state.
resource "azurerm_linux_virtual_machine_scale_set" "cache" {
  name                = "cache"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard_D4ds_v5"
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
    caching              = "ReadOnly"
    storage_account_type = "Standard_LRS"
    diff_disk_settings {
      option    = "Local"
      placement = "ResourceDisk"
    }
  }

  network_interface {
    name    = "nic"
    primary = true
    ip_configuration {
      name      = "internal"
      primary   = true
      subnet_id = local.subnet

      public_ip_address {
        name = "cache"
      }
    }
  }
}
