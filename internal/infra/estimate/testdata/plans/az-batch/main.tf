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

resource "azurerm_batch_account" "main" {
  name                = "example"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
}

resource "azurerm_batch_pool" "fixed" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "fixed"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "STANDARD_D2S_V5"
  node_agent_sku_id   = "batch.node.ubuntu 22.04"

  fixed_scale {
    target_dedicated_nodes = 3
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

# Runs Windows, on a licence Azure charges for.
resource "azurerm_batch_pool" "windows" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "windows"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "Standard_D2s_v5"
  node_agent_sku_id   = "batch.node.windows amd64"

  fixed_scale {
    target_dedicated_nodes = 1
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

# Runs Windows on the customer's own licence.
resource "azurerm_batch_pool" "windows_licensed" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "windows_licensed"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "Standard_D2s_v5"
  node_agent_sku_id   = "batch.node.windows amd64"
  license_type        = "Windows_Server"

  fixed_scale {
    target_dedicated_nodes = 1
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

# Keeps one dedicated node and four Spot nodes.
resource "azurerm_batch_pool" "spot" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "spot"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "Standard_D2s_v5"
  node_agent_sku_id   = "batch.node.ubuntu 22.04"

  fixed_scale {
    target_dedicated_nodes    = 1
    target_low_priority_nodes = 4
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

# Runs no node until its formula starts one.
resource "azurerm_batch_pool" "scales" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "scales"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "Standard_D4s_v5"
  node_agent_sku_id   = "batch.node.ubuntu 22.04"

  auto_scale {
    evaluation_interval = "PT15M"
    formula             = "$TargetDedicatedNodes = 0;"
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

resource "azurerm_batch_pool" "scales_quiet" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "scales_quiet"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "Standard_D4s_v5"
  node_agent_sku_id   = "batch.node.ubuntu 22.04"

  auto_scale {
    evaluation_interval = "PT15M"
    formula             = "$TargetLowPriorityNodes = 0;"
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

# Its three nodes run in the working hours alone.
resource "azurerm_batch_pool" "stopped" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "stopped"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "Standard_D2s_v5"
  node_agent_sku_id   = "batch.node.ubuntu 22.04"

  fixed_scale {
    target_dedicated_nodes = 3
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

# Keeps no dedicated node.
resource "azurerm_batch_pool" "spot_only" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "spot_only"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "Standard_D2s_v5"
  node_agent_sku_id   = "batch.node.ubuntu 22.04"

  fixed_scale {
    target_dedicated_nodes    = 0
    target_low_priority_nodes = 1
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

# Azure sells no VM of these sizes in the region.
resource "azurerm_batch_pool" "unsold" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "unsold"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "Standard_Example_v9"
  node_agent_sku_id   = "batch.node.ubuntu 22.04"

  fixed_scale {
    target_dedicated_nodes = 1
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

resource "azurerm_batch_pool" "unsold_capitals" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "unsold_capitals"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "STANDARD_DS14_V2"
  node_agent_sku_id   = "batch.node.ubuntu 22.04"

  fixed_scale {
    target_dedicated_nodes = 1
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

# Values the plan does not know until apply.
resource "azurerm_batch_pool" "size_later" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "size_later"
  account_name        = azurerm_batch_account.main.name
  vm_size             = terraform_data.later.output
  node_agent_sku_id   = "batch.node.ubuntu 22.04"

  fixed_scale {
    target_dedicated_nodes = 1
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

resource "azurerm_batch_pool" "nodes_later" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "nodes_later"
  account_name        = azurerm_batch_account.main.name
  vm_size             = "Standard_D2s_v5"
  node_agent_sku_id   = "batch.node.ubuntu 22.04"

  fixed_scale {
    target_dedicated_nodes = length(terraform_data.later.output)
  }

  storage_image_reference {
    publisher = "microsoft-azure-batch"
    offer     = "ubuntu-server-container"
    sku       = "20-04-lts"
    version   = "latest"
  }
}

resource "azurerm_virtual_network" "main" {
  name                = "example"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  address_space       = ["10.0.0.0/16"]
}

resource "azurerm_subnet" "main" {
  name                 = "main"
  resource_group_name  = azurerm_resource_group.main.name
  virtual_network_name = azurerm_virtual_network.main.name
  address_prefixes     = ["10.0.0.0/24"]
}

# Two VMs, each with a disk of 100 GB and one of 1 TB.
resource "azurerm_virtual_machine_scale_set" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-main"
  upgrade_policy_mode = "Manual"

  sku {
    name     = "Standard_D2s_v5"
    tier     = "Standard"
    capacity = 2
  }

  storage_profile_image_reference {
    publisher = "Canonical"
    offer     = "0001-com-ubuntu-server-jammy"
    sku       = "22_04-lts"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
  }

  storage_profile_data_disk {
    lun               = 0
    create_option     = "Empty"
    managed_disk_type = "Premium_LRS"
    disk_size_gb      = 100
  }

  storage_profile_data_disk {
    lun               = 1
    create_option     = "Empty"
    managed_disk_type = "StandardSSD_LRS"
    disk_size_gb      = 1024
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}

resource "azurerm_virtual_machine_scale_set" "windows" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-windows"
  upgrade_policy_mode = "Manual"

  sku {
    name     = "Standard_D2s_v5"
    tier     = "Standard"
    capacity = 1
  }

  storage_profile_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  os_profile_windows_config {
    provision_vm_agent = true
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}

resource "azurerm_virtual_machine_scale_set" "windows_licensed" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-windows-licensed"
  upgrade_policy_mode = "Manual"
  license_type        = "Windows_Server"

  sku {
    name     = "Standard_D2s_v5"
    tier     = "Standard"
    capacity = 1
  }

  storage_profile_image_reference {
    publisher = "MicrosoftWindowsServer"
    offer     = "WindowsServer"
    sku       = "2022-datacenter"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
    os_type           = "Windows"
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}

resource "azurerm_virtual_machine_scale_set" "red_hat" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-red-hat"
  upgrade_policy_mode = "Manual"

  sku {
    name     = "Standard_D4s_v5"
    tier     = "Standard"
    capacity = 1
  }

  storage_profile_image_reference {
    publisher = "RedHat"
    offer     = "RHEL"
    sku       = "9-lvm-gen2"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}

# The image has SQL Server in it, on Windows Server.
resource "azurerm_virtual_machine_scale_set" "sql" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-sql"
  upgrade_policy_mode = "Manual"

  sku {
    name     = "Standard_D4s_v5"
    tier     = "Standard"
    capacity = 2
  }

  storage_profile_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "standard-gen2"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  os_profile_windows_config {
    provision_vm_agent = true
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}

# Runs an image a publisher sells.
resource "azurerm_virtual_machine_scale_set" "plan" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-plan"
  upgrade_policy_mode = "Manual"

  plan {
    name      = "example"
    product   = "example"
    publisher = "example"
  }

  sku {
    name     = "Standard_D2s_v5"
    tier     = "Standard"
    capacity = 1
  }

  storage_profile_image_reference {
    publisher = "Canonical"
    offer     = "0001-com-ubuntu-server-jammy"
    sku       = "22_04-lts"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}

resource "azurerm_virtual_machine_scale_set" "low_priority" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-low-priority"
  upgrade_policy_mode = "Manual"
  priority            = "Low"
  eviction_policy     = "Delete"

  sku {
    name     = "Standard_D2s_v5"
    tier     = "Standard"
    capacity = 4
  }

  storage_profile_image_reference {
    publisher = "Canonical"
    offer     = "0001-com-ubuntu-server-jammy"
    sku       = "22_04-lts"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id

      public_ip_address_configuration {
        name              = "main"
        idle_timeout      = 4
        domain_name_label = "example"
      }
    }
  }
}

# Its OS disks are page blobs in a storage account.
resource "azurerm_virtual_machine_scale_set" "blobs" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-blobs"
  upgrade_policy_mode = "Manual"

  sku {
    name     = "Standard_D2s_v5"
    tier     = "Standard"
    capacity = 1
  }

  storage_profile_image_reference {
    publisher = "Canonical"
    offer     = "0001-com-ubuntu-server-jammy"
    sku       = "22_04-lts"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option  = "FromImage"
    name           = "os"
    vhd_containers = ["https://example.blob.core.windows.net/disks"]
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}

# Keeps no fewer than three VMs.
resource "azurerm_virtual_machine_scale_set" "scales" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-scales"
  upgrade_policy_mode = "Manual"

  sku {
    name     = "Standard_D2s_v5"
    tier     = "Standard"
    capacity = 1
  }

  storage_profile_image_reference {
    publisher = "Canonical"
    offer     = "0001-com-ubuntu-server-jammy"
    sku       = "22_04-lts"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
  }

  storage_profile_data_disk {
    lun               = 0
    create_option     = "Empty"
    managed_disk_type = "Standard_LRS"
    disk_size_gb      = 64
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}

# Its usage file says how many VMs it runs.
resource "azurerm_virtual_machine_scale_set" "scales_stated" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-scales-stated"
  upgrade_policy_mode = "Manual"

  sku {
    name     = "Standard_D2s_v5"
    tier     = "Standard"
    capacity = 1
  }

  storage_profile_image_reference {
    publisher = "Canonical"
    offer     = "0001-com-ubuntu-server-jammy"
    sku       = "22_04-lts"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}

resource "azurerm_monitor_autoscale_setting" "scales" {
  name                = "example-scales"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_virtual_machine_scale_set.scales.id

  profile {
    name = "main"

    capacity {
      default = 3
      minimum = 3
      maximum = 9
    }
  }
}

resource "azurerm_monitor_autoscale_setting" "scales_stated" {
  name                = "example-scales_stated"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_virtual_machine_scale_set.scales_stated.id

  profile {
    name = "main"

    capacity {
      default = 3
      minimum = 3
      maximum = 9
    }
  }
}

resource "azurerm_virtual_machine_scale_set" "count_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-count-later"
  upgrade_policy_mode = "Manual"

  sku {
    name     = "Standard_D2s_v5"
    tier     = "Standard"
    capacity = length(terraform_data.later.output)
  }

  storage_profile_image_reference {
    publisher = "Canonical"
    offer     = "0001-com-ubuntu-server-jammy"
    sku       = "22_04-lts"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}

resource "azurerm_virtual_machine_scale_set" "disk_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-disk-later"
  upgrade_policy_mode = "Manual"

  sku {
    name     = "Standard_D2s_v5"
    tier     = "Standard"
    capacity = 1
  }

  storage_profile_image_reference {
    publisher = "Canonical"
    offer     = "0001-com-ubuntu-server-jammy"
    sku       = "22_04-lts"
    version   = "latest"
  }

  storage_profile_os_disk {
    create_option     = "FromImage"
    managed_disk_type = "Standard_LRS"
  }

  storage_profile_data_disk {
    lun               = 0
    create_option     = "Empty"
    managed_disk_type = "Premium_LRS"
    disk_size_gb      = length(terraform_data.later.output)
  }

  os_profile {
    computer_name_prefix = "example"
    admin_username       = "example"
    admin_password       = "Example-Password-1"
  }

  network_profile {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = azurerm_subnet.main.id
    }
  }
}
