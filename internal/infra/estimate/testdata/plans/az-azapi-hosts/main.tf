terraform {
  required_providers {
    azapi = { source = "Azure/azapi", version = "2.14.0" }
  }
}

# The plan beside this file is written by hand, from the schema of azapi 2.14.0:
# no run of the provider made it.
provider "azapi" {
  subscription_id = "00000000-0000-0000-0000-000000000000"
  tenant_id       = "00000000-0000-0000-0000-000000000000"
}

resource "azapi_resource" "main" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  name = "example"
  location = "westeurope"
}

resource "azapi_resource" "group" {
  type = "Microsoft.Compute/hostGroups@2024-11-01"
  name = "hosts"
  parent_id = azapi_resource.main.id
  location = azapi_resource.main.location
  body = {
    properties = {
      platformFaultDomainCount = 1
    }
  }
}

# A SKU that azurerm does not take yet.
resource "azapi_resource" "newest" {
  type = "Microsoft.Compute/hostGroups/hosts@2024-11-01"
  name = "newest"
  parent_id = azapi_resource.group.id
  location = azapi_resource.main.location
  body = {
    sku = {
      name = "Easv6-Type1"
    }
  }
}

resource "azapi_resource" "on_host" {
  type = "Microsoft.Compute/virtualMachines@2024-11-01"
  name = "onhost"
  parent_id = azapi_resource.main.id
  location = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName = "onhost"
        adminUsername = "operator"
        linuxConfiguration = {
          disablePasswordAuthentication = true
        }
      }
      storageProfile = {
        imageReference = {
          publisher = "Canonical"
          offer = "ubuntu-24_04-lts"
          sku = "server"
          version = "latest"
        }
        osDisk = {
          createOption = "FromImage"
          diskSizeGB = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
      host = {
        id = azapi_resource.newest.id
      }
    }
  }
}

# The Windows licence stated here is for every VM on the host.
resource "azapi_resource" "licensed" {
  type = "Microsoft.Compute/hostGroups/hosts@2024-11-01"
  name = "licensed"
  parent_id = azapi_resource.group.id
  location = azapi_resource.main.location
  body = {
    sku = {
      name = "Easv6-Type1"
    }
    properties = {
      licenseType = "Windows_Server_Hybrid"
    }
  }
}

resource "azapi_resource" "windows" {
  type = "Microsoft.Compute/virtualMachines@2024-11-01"
  name = "windows"
  parent_id = azapi_resource.main.id
  location = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_E2as_v6"
      }
      osProfile = {
        computerName = "windows"
        adminUsername = "operator"
        adminPassword = "an example, not a password"
        windowsConfiguration = {
          provisionVMAgent = true
        }
      }
      storageProfile = {
        imageReference = {
          publisher = "MicrosoftWindowsServer"
          offer = "WindowsServer"
          sku = "2022-datacenter-azure-edition"
          version = "latest"
        }
        osDisk = {
          createOption = "FromImage"
          diskSizeGB = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
      host = {
        id = azapi_resource.licensed.id
      }
    }
  }
}
