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

resource "azurerm_virtual_network" "main" {
  name                = "main"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = ["10.0.0.0/16"]
}

resource "azurerm_subnet" "main" {
  name                 = "main"
  resource_group_name  = azurerm_resource_group.main.name
  virtual_network_name = azurerm_virtual_network.main.name
  address_prefixes     = ["10.0.1.0/24"]
}

resource "azurerm_network_interface" "main" {
  count               = 2
  name                = "main-${count.index}"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name

  ip_configuration {
    name                          = "internal"
    subnet_id                     = azurerm_subnet.main.id
    private_ip_address_allocation = "Dynamic"
  }
}

# Two VMs start from disks made beside them, which pay for themselves.
resource "azurerm_managed_disk" "restored" {
  count                = 2
  name                 = "restored-${count.index}"
  location             = azurerm_resource_group.main.location
  resource_group_name  = azurerm_resource_group.main.name
  storage_account_type = "Premium_LRS"
  create_option        = "Copy"
  source_resource_id   = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/snapshots/restored"
  os_type              = "Linux"
  disk_size_gb         = 128
}

resource "azurerm_linux_virtual_machine" "restored" {
  name                  = "restored"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  size                  = "Standard_D2s_v5"
  network_interface_ids = [azurerm_network_interface.main[0].id]
  os_managed_disk_id    = azurerm_managed_disk.restored[0].id

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }
}

resource "azurerm_virtual_machine" "restored" {
  name                  = "restored-again"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  vm_size               = "Standard_D2s_v5"
  network_interface_ids = [azurerm_network_interface.main[1].id]

  storage_os_disk {
    name              = azurerm_managed_disk.restored[1].name
    managed_disk_id   = azurerm_managed_disk.restored[1].id
    managed_disk_type = "Premium_LRS"
    disk_size_gb      = 128
    create_option     = "Attach"
    os_type           = "Linux"
  }
}

# A module that takes its machines as a map hands on null for the disk that
# none of them states. The plan shows the id as known after apply.
module "machines" {
  source              = "./machines"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name

  machines = {
    web = {
      size       = "Standard_D2s_v5"
      interfaces = [azurerm_network_interface.main[0].id]
    }
  }
}
