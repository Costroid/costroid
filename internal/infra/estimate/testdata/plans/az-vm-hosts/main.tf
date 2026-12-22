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

resource "azurerm_dedicated_host_group" "main" {
  name                        = "hosts"
  location                    = azurerm_resource_group.main.location
  resource_group_name         = azurerm_resource_group.main.name
  platform_fault_domain_count = 1
  automatic_placement_enabled = true
  zone                        = "1"
}

resource "azurerm_dedicated_host" "main" {
  name                    = "host"
  location                = azurerm_resource_group.main.location
  dedicated_host_group_id = azurerm_dedicated_host_group.main.id
  sku_name                = "DSv3-Type3"
  platform_fault_domain   = 0
}

# It brings the licence of Windows to the VMs on it.
resource "azurerm_dedicated_host" "windows" {
  name                    = "windows"
  location                = azurerm_resource_group.main.location
  dedicated_host_group_id = azurerm_dedicated_host_group.main.id
  sku_name                = "DDSv4-Type2"
  platform_fault_domain   = 0
  license_type            = "Windows_Server_Hybrid"
}

# A SKU the price list does not hold.
resource "azurerm_dedicated_host" "unpriced" {
  name                    = "unpriced"
  location                = azurerm_resource_group.main.location
  dedicated_host_group_id = azurerm_dedicated_host_group.main.id
  sku_name                = "DSv3-Type1"
  platform_fault_domain   = 0
}

variable "no_host" {
  type    = string
  default = null
}

# A host the plan makes: its id waits for the apply.
resource "azurerm_linux_virtual_machine" "on_host" {
  name                  = "on_host"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/on_host"]
  dedicated_host_id     = azurerm_dedicated_host.main.id

  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false

  os_disk {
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

# A group of hosts that is there already.
resource "azurerm_windows_virtual_machine" "in_group" {
  name                    = "in_group"
  location                = azurerm_resource_group.main.location
  resource_group_name     = azurerm_resource_group.main.name
  size                    = "Standard_D2s_v5"
  network_interface_ids   = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/in_group"]
  dedicated_host_group_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/hostGroups/shared"

  admin_username = "ops"
  admin_password = "Invented-Password-1"

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 64
  }

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }
}

# A Windows VM on the host with the licence.
resource "azurerm_windows_virtual_machine" "on_windows" {
  name                  = "on_windows"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/on_windows"]
  dedicated_host_id     = azurerm_dedicated_host.windows.id

  admin_username = "ops"
  admin_password = "Invented-Password-1"

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 64
  }

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }
}

# A host that a variable leaves out is none.
resource "azurerm_linux_virtual_machine" "alone" {
  name                  = "alone"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/alone"]
  dedicated_host_id     = var.no_host

  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false

  os_disk {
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

# A scale set on the hosts of the plan.
resource "azurerm_linux_virtual_machine_scale_set" "web" {
  name                = "web"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard_D2s_v5"
  instances           = 2
  zones               = ["1"]
  host_group_id       = azurerm_dedicated_host_group.main.id

  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false

  os_disk {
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

  network_interface {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/main"
    }
  }
}

# A Windows one.
resource "azurerm_windows_virtual_machine_scale_set" "desk" {
  name                = "desk"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard_D2s_v5"
  instances           = 2
  zones               = ["1"]
  host_group_id       = azurerm_dedicated_host_group.main.id

  admin_username = "ops"
  admin_password = "Invented-Password-1"

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 64
  }

  source_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }

  network_interface {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/main"
    }
  }
}

resource "azurerm_kubernetes_cluster" "main" {
  name                = "main"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  dns_prefix          = "main"

  default_node_pool {
    name          = "system"
    vm_size       = "Standard_D2s_v5"
    node_count    = 1
    host_group_id = azurerm_dedicated_host_group.main.id

    upgrade_settings {
      max_surge = "10%"
    }
  }

  identity {
    type = "SystemAssigned"
  }

  node_provisioning_profile {
    mode = "Manual"
  }
}

resource "azurerm_kubernetes_cluster_node_pool" "work" {
  name                  = "work"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.main.id
  vm_size               = "Standard_D2s_v5"
  node_count            = 2
  host_group_id         = azurerm_dedicated_host_group.main.id
}
