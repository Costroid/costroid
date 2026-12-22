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

# A value the plan does not know until apply.
resource "terraform_data" "later" {
  input = "x"
}

resource "azurerm_linux_virtual_machine" "ubuntu" {
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  name                            = "ubuntu"
  size                            = "Standard_D2s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/ubuntu"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ubuntu2204"
    sku       = "standard"
    version   = "latest"
  }
}

resource "azurerm_linux_virtual_machine" "pro" {
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  name                            = "pro"
  size                            = "Standard_D4s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/pro"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ubuntupro2204"
    sku       = "web"
    version   = "latest"
  }
}

resource "azurerm_linux_virtual_machine" "red_hat" {
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  name                            = "red-hat"
  size                            = "Standard_D4s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/red_hat"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-rhel9"
    sku       = "standard"
    version   = "latest"
  }
}

resource "azurerm_linux_virtual_machine" "suse" {
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  name                            = "suse"
  size                            = "Standard_D8s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/suse"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2019-sles15"
    sku       = "enterprise-gen2"
    version   = "latest"
  }
}

resource "azurerm_linux_virtual_machine" "developer" {
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  name                            = "developer"
  size                            = "Standard_D2s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/developer"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ubuntu2204"
    sku       = "sqldev"
    version   = "latest"
  }
}

resource "azurerm_linux_virtual_machine" "developer_red_hat" {
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  name                            = "developer-red-hat"
  size                            = "Standard_D2s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/developer_red_hat"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-rhel9"
    sku       = "sqldev"
    version   = "latest"
  }
}

resource "azurerm_linux_virtual_machine" "later" {
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  name                            = "later"
  size                            = "Standard_D2s_v5"
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  network_interface_ids           = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/later"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ubuntu2204"
    sku       = terraform_data.later.output
    version   = "latest"
  }
}

resource "azurerm_windows_virtual_machine" "large" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "large"
  size                  = "Standard_D8s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/large"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "web-gen2"
    version   = "latest"
  }
}

resource "azurerm_windows_virtual_machine" "constrained" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "constrained"
  size                  = "Standard_E8-4ds_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/constrained"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "standard-gen2"
    version   = "latest"
  }
}

resource "azurerm_windows_virtual_machine" "unnamed" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "unnamed"
  size                  = "Standard_D2s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/unnamed"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2025-ws2025"
    sku       = "core-gen2"
    version   = "latest"
  }
}

resource "azurerm_windows_virtual_machine" "own" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "own"
  size                  = "Standard_D4s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/own"]
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
    disk_size_gb         = 128
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "standard-gen2"
    version   = "latest"
  }
}

resource "azurerm_mssql_virtual_machine" "own" {
  virtual_machine_id = azurerm_windows_virtual_machine.own.id
  sql_license_type   = "AHUB"
}

resource "azurerm_windows_virtual_machine_scale_set" "farm" {
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  name                 = "farm"
  computer_name_prefix = "farm"
  sku                  = "Standard_D4s_v5"
  instances            = 3
  admin_username       = "ops"
  admin_password       = "Invented-Password-1"
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "web-gen2"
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

resource "azurerm_linux_virtual_machine_scale_set" "farm" {
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  name                            = "linux-farm"
  sku                             = "Standard_D4s_v5"
  instances                       = 2
  admin_username                  = "ops"
  admin_password                  = "Invented-Password-1"
  disable_password_authentication = false
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ubuntu2204"
    sku       = "web"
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

resource "azurerm_orchestrated_virtual_machine_scale_set" "farm" {
  resource_group_name         = azurerm_resource_group.main.name
  location                    = azurerm_resource_group.main.location
  name                        = "mixed-farm"
  platform_fault_domain_count = 1
  sku_name                    = "Standard_D4s_v5"
  instances                   = 2
  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "StandardSSD_LRS"
  }
  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "standard-gen2"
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
  os_profile {
    windows_configuration {
      computer_name_prefix = "farm"
      admin_username       = "ops"
      admin_password       = "Invented-Password-1"
    }
  }
}

resource "azurerm_virtual_machine" "old" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "old"
  vm_size               = "Standard_D4s_v5"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/old"]
  storage_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "SQL2019-WS2019"
    sku       = "Standard"
    version   = "latest"
  }
  storage_os_disk {
    name              = "old"
    create_option     = "FromImage"
    managed_disk_type = "StandardSSD_LRS"
    disk_size_gb      = 128
  }
  os_profile {
    computer_name  = "old"
    admin_username = "ops"
    admin_password = "Invented-Password-1"
  }
  os_profile_windows_config {}
}
