terraform {
  required_providers {
    azapi = { source = "Azure/azapi", version = "2.14.0" }
  }
}

# No Azure account: the provider takes an unsigned token from
# scripts/infra-token, whose address IDENTITY_ENDPOINT held for the plan beside
# this file. The plan reads nothing from Azure.
provider "azapi" {
  subscription_id = "00000000-0000-0000-0000-000000000000"
  tenant_id       = "00000000-0000-0000-0000-000000000000"
  use_msi         = true
}

locals {
  group = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example"
}

# Ubuntu's image has a disk of 30 GiB, and the body states no size.
resource "azapi_resource" "ubuntu" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "ubuntu"
  parent_id = local.group
  location  = "westeurope"
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "ubuntu"
        adminUsername = "operator"
        linuxConfiguration = {
          disablePasswordAuthentication = true
        }
      }
      storageProfile = {
        imageReference = {
          publisher = "Canonical"
          offer     = "ubuntu-24_04-lts"
          sku       = "server"
          version   = "latest"
        }
        osDisk = {
          createOption = "FromImage"
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
    }
  }
}

# Windows Server's image has one of 127 GiB, in each of two machines.
resource "azapi_resource" "windows" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-11-01"
  name      = "windows"
  parent_id = local.group
  location  = "westeurope"
  body = {
    sku = {
      name     = "Standard_D2s_v5"
      tier     = "Standard"
      capacity = 2
    }
    properties = {
      orchestrationMode = "Uniform"
      upgradePolicy = {
        mode = "Manual"
      }
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "win"
          adminUsername      = "operator"
          windowsConfiguration = {
            provisionVMAgent = true
          }
        }
        storageProfile = {
          imageReference = {
            publisher = "MicrosoftWindowsServer"
            offer     = "WindowsServer"
            sku       = "2025-datacenter-g2"
            version   = "latest"
          }
          osDisk = {
            createOption = "FromImage"
            managedDisk = {
              storageAccountType = "Premium_LRS"
            }
          }
        }
        networkProfile = {
          networkInterfaceConfigurations = [
            {
              name = "main"
              properties = {
                primary = true
                ipConfigurations = [
                  {
                    name = "main"
                    properties = {
                      subnet = {
                        id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/web"
                      }
                    }
                  },
                ]
              }
            },
          ]
        }
      }
    }
  }
}
