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

resource "azurerm_linux_virtual_machine" "batch" {
  name                            = "batch"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_D2s_v5"
  priority                        = "Spot"
  eviction_policy                 = "Deallocate"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/networkInterfaces/shared"]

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
}

resource "azurerm_windows_virtual_machine" "desk" {
  name                  = "desk"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  priority              = "Spot"
  eviction_policy       = "Deallocate"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/networkInterfaces/shared"]

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
    disk_size_gb         = 128
  }
}

# The licence is the customer's own, so the Linux price holds.
resource "azurerm_windows_virtual_machine" "licensed" {
  name                  = "licensed"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D4s_v5"
  priority              = "Spot"
  eviction_policy       = "Deallocate"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/networkInterfaces/shared"]
  license_type          = "Windows_Server"

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
    disk_size_gb         = 128
  }
}

# Azure takes the VM back when the price passes its cap.
resource "azurerm_linux_virtual_machine" "capped" {
  name                            = "capped"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_D4s_v5"
  priority                        = "Spot"
  eviction_policy                 = "Deallocate"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/networkInterfaces/shared"]
  max_bid_price                   = 0.05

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
}

# The prices of the tests hold no Spot price for this size.
resource "azurerm_linux_virtual_machine" "large" {
  name                            = "large"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_E96s_v5"
  priority                        = "Spot"
  eviction_policy                 = "Deallocate"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/networkInterfaces/shared"]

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
}

# Red Hat images, and a setting that keeps at least two VMs.
resource "azurerm_linux_virtual_machine_scale_set" "workers" {
  name                            = "workers"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  sku                             = "Standard_D2s_v5"
  instances                       = 3
  priority                        = "Spot"
  eviction_policy                 = "Delete"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false

  source_image_reference {
    publisher = "RedHat"
    offer     = "RHEL"
    sku       = "9-lvm-gen2"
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
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/virtualNetworks/shared/subnets/shared"
    }
  }
}

resource "azurerm_monitor_autoscale_setting" "workers" {
  name                = "workers"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  target_resource_id  = azurerm_linux_virtual_machine_scale_set.workers.id

  profile {
    name = "default"
    capacity {
      default = 2
      minimum = 2
      maximum = 10
    }
  }
}

resource "azurerm_windows_virtual_machine_scale_set" "win" {
  name                = "win"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard_D4s_v5"
  instances           = 2
  priority            = "Spot"
  eviction_policy     = "Delete"
  admin_username      = "ops"
  admin_password      = "Invented-Password-1"

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
    disk_size_gb         = 128
  }

  network_interface {
    name    = "nic"
    primary = true
    ip_configuration {
      name      = "internal"
      primary   = true
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/virtualNetworks/shared/subnets/shared"
    }
  }
}

resource "azurerm_monitor_autoscale_setting" "win" {
  name                = "win"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  target_resource_id  = azurerm_windows_virtual_machine_scale_set.win.id

  profile {
    name = "default"
    capacity {
      default = 4
      minimum = 4
      maximum = 10
    }
  }
}

resource "azurerm_windows_virtual_machine_scale_set" "plain" {
  name                = "plain"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard_D2s_v5"
  instances           = 2
  priority            = "Spot"
  eviction_policy     = "Delete"
  admin_username      = "ops"
  admin_password      = "Invented-Password-1"

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
    disk_size_gb         = 128
  }

  network_interface {
    name    = "nic"
    primary = true
    ip_configuration {
      name      = "internal"
      primary   = true
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/virtualNetworks/shared/subnets/shared"
    }
  }
}

resource "azurerm_orchestrated_virtual_machine_scale_set" "mixed" {
  name                        = "mixed"
  location                    = azurerm_resource_group.main.location
  resource_group_name         = azurerm_resource_group.main.name
  sku_name                    = "Standard_D2s_v5"
  instances                   = 4
  platform_fault_domain_count = 1
  priority                    = "Spot"
  eviction_policy             = "Delete"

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
    storage_account_type = "Standard_LRS"
    disk_size_gb         = 32
  }

  network_interface {
    name    = "nic"
    primary = true
    ip_configuration {
      name      = "internal"
      primary   = true
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/virtualNetworks/shared/subnets/shared"
    }
  }
}

resource "azurerm_monitor_autoscale_setting" "mixed" {
  name                = "mixed"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  target_resource_id  = azurerm_orchestrated_virtual_machine_scale_set.mixed.id

  profile {
    name = "default"
    capacity {
      default = 5
      minimum = 5
      maximum = 10
    }
  }
}

resource "azurerm_orchestrated_virtual_machine_scale_set" "winmix" {
  name                        = "winmix"
  location                    = azurerm_resource_group.main.location
  resource_group_name         = azurerm_resource_group.main.name
  sku_name                    = "Standard_D2s_v5"
  instances                   = 2
  platform_fault_domain_count = 1
  priority                    = "Spot"
  eviction_policy             = "Delete"

  os_profile {
    windows_configuration {
      admin_username = "ops"
      admin_password = "Invented-Password-1"
    }
  }

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Standard_LRS"
    disk_size_gb         = 128
  }

  network_interface {
    name    = "nic"
    primary = true
    ip_configuration {
      name      = "internal"
      primary   = true
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/shared/providers/Microsoft.Network/virtualNetworks/shared/subnets/shared"
    }
  }
}

resource "azurerm_kubernetes_cluster" "main" {
  name                = "main"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  dns_prefix          = "main"

  default_node_pool {
    name            = "system"
    vm_size         = "Standard_D2s_v5"
    node_count      = 1
    os_disk_size_gb = 32
  }

  identity {
    type = "SystemAssigned"
  }

  node_provisioning_profile {
    mode = "Manual"
  }
}

resource "azurerm_kubernetes_cluster_node_pool" "spot" {
  name                  = "spot"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.main.id
  vm_size               = "Standard_D4s_v5"
  priority              = "Spot"
  eviction_policy       = "Delete"
  os_disk_size_gb       = 64
  node_count            = 3
}

resource "azurerm_kubernetes_cluster_node_pool" "scaled" {
  name                  = "scaled"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.main.id
  vm_size               = "Standard_D4s_v5"
  priority              = "Spot"
  eviction_policy       = "Delete"
  os_disk_size_gb       = 64
  auto_scaling_enabled  = true
  min_count             = 2
  max_count             = 9
}

resource "azurerm_kubernetes_cluster_node_pool" "winp" {
  name                  = "winp"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.main.id
  vm_size               = "Standard_D2s_v5"
  priority              = "Spot"
  eviction_policy       = "Delete"
  os_disk_size_gb       = 128
  node_count            = 2
  os_type               = "Windows"
}
