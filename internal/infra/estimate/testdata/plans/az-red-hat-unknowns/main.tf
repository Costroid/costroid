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

resource "azurerm_virtual_network" "seed" {
  name                = "seed"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  address_space       = ["10.0.0.0/16"]
}

# Red Hat's images with high availability cost more, which is not priced.
resource "azurerm_linux_virtual_machine" "clustered" {
  name                            = "clustered"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_D2s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["${local.nic}/clustered"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 64
  }

  source_image_reference {
    publisher = "RedHat"
    offer     = "RHEL-HA"
    sku       = "9_4"
    version   = "latest"
  }
}

resource "azurerm_linux_virtual_machine" "clustered_older" {
  name                            = "clustered_older"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_D2s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["${local.nic}/clustered_older"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 64
  }

  source_image_reference {
    publisher = "RedHat"
    offer     = "RHEL"
    sku       = "RHEL-HA"
    version   = "latest"
  }
}

# The licence for SAP costs more as well.
resource "azurerm_linux_virtual_machine" "sap" {
  name                            = "sap"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_G2"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["${local.nic}/sap"]
  license_type                    = "RHEL_SAPHA"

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

# A size whose name does not state its vCPUs.
resource "azurerm_linux_virtual_machine" "large" {
  name                            = "large"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_G2"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["${local.nic}/large"]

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

# A count of vCPUs the price list states no licence for.
resource "azurerm_linux_virtual_machine" "odd" {
  name                            = "odd"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_M176s_v3"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["${local.nic}/odd"]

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

# The publisher of the image is not known until apply.
resource "azurerm_linux_virtual_machine" "image_later" {
  name                            = "image_later"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = "Standard_D2s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["${local.nic}/image_later"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 64
  }

  source_image_reference {
    publisher = length(azurerm_virtual_network.seed.id) > 0 ? "RedHat" : "Canonical"
    offer     = "RHEL"
    sku       = "9-lvm-gen2"
    version   = "latest"
  }
}

# The size is not known until apply.
resource "azurerm_linux_virtual_machine" "size_later" {
  name                            = "size_later"
  location                        = azurerm_resource_group.main.location
  resource_group_name             = azurerm_resource_group.main.name
  size                            = length(azurerm_virtual_network.seed.id) > 0 ? "Standard_D2s_v5" : "Standard_D4s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["${local.nic}/size_later"]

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

# Another publisher's image, on the older types.
resource "azurerm_virtual_machine" "suse" {
  name                  = "suse"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  vm_size               = "Standard_D2s_v5"
  network_interface_ids = ["${local.nic}/suse"]

  storage_image_reference {
    publisher = "SUSE"
    offer     = "sles-15-sp6"
    sku       = "gen2"
    version   = "latest"
  }

  storage_os_disk {
    name              = "suse-os"
    caching           = "ReadWrite"
    create_option     = "FromImage"
    managed_disk_type = "Premium_LRS"
    disk_size_gb      = 64
  }

  os_profile {
    computer_name  = "suse"
    admin_username = "ops"
    admin_password = "Invented-Password-1"
  }

  os_profile_linux_config {
    disable_password_authentication = false
  }
}

resource "azurerm_virtual_machine" "own_image" {
  name                  = "own_image"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  vm_size               = "Standard_D2s_v5"
  network_interface_ids = ["${local.nic}/own_image"]

  storage_image_reference {
    id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/images/base"
  }

  storage_os_disk {
    name              = "own_image-os"
    caching           = "ReadWrite"
    create_option     = "FromImage"
    managed_disk_type = "Premium_LRS"
    disk_size_gb      = 64
  }

  os_profile {
    computer_name  = "own_image"
    admin_username = "ops"
    admin_password = "Invented-Password-1"
  }

  os_profile_linux_config {
    disable_password_authentication = false
  }
}

resource "azurerm_orchestrated_virtual_machine_scale_set" "suse" {
  name                        = "suse"
  location                    = azurerm_resource_group.main.location
  resource_group_name         = azurerm_resource_group.main.name
  platform_fault_domain_count = 1
  sku_name                    = "Standard_D2s_v5"
  instances                   = 1

  os_profile {
    linux_configuration {
      admin_username                  = "ops"
      admin_password                  = "Invented-Password-1"
      disable_password_authentication = false
    }
  }

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 64
  }

  source_image_reference {
    publisher = "SUSE"
    offer     = "sles-15-sp6"
    sku       = "gen2"
    version   = "latest"
  }

  network_interface {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/app"
    }
  }
}

# A scale set whose VMs are part Spot.
resource "azurerm_orchestrated_virtual_machine_scale_set" "spread" {
  name                        = "spread"
  location                    = azurerm_resource_group.main.location
  resource_group_name         = azurerm_resource_group.main.name
  platform_fault_domain_count = 1
  sku_name                    = "Standard_D2s_v5"
  instances                   = 4
  priority                    = "Spot"
  eviction_policy             = "Delete"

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

  network_interface {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/app"
    }
  }
}
