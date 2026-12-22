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

data "azapi_resource" "shared" {
  type                   = "Microsoft.Resources/resourceGroups@2024-03-01"
  name                   = "shared"
  response_export_values = ["*"]
  depends_on             = [azapi_resource.main]
}

resource "azapi_resource" "main" {
  type     = "Microsoft.Resources/resourceGroups@2024-03-01"
  name     = "example"
  location = "westeurope"
}

# Its data disk is a resource, and priced as one.
resource "azapi_resource" "app" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "app"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "app"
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
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
        dataDisks = [
          {
            lun          = 0
            createOption = "Attach"
            managedDisk = {
              id = azapi_resource.data.id
            }
          },
        ]
      }
    }
  }
}

resource "azapi_resource" "data" {
  type      = "Microsoft.Compute/disks@2024-03-02"
  name      = "data"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Premium_LRS"
    }
    properties = {
      diskSizeGB = 256
      creationData = {
        createOption = "Empty"
      }
    }
  }
}

resource "azapi_resource" "office" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "office"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D4s_v5"
      }
      osProfile = {
        computerName  = "office"
        adminUsername = "operator"
        windowsConfiguration = {
          provisionVMAgent = true
        }
      }
      storageProfile = {
        imageReference = {
          publisher = "MicrosoftWindowsServer"
          offer     = "WindowsServer"
          sku       = "2022-datacenter-azure-edition"
          version   = "latest"
        }
        osDisk = {
          createOption = "FromImage"
          diskSizeGB   = 128
          managedDisk = {
            storageAccountType = "StandardSSD_LRS"
          }
        }
      }
    }
  }
}

resource "azapi_resource" "licensed" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "licensed"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D4s_v5"
      }
      osProfile = {
        computerName  = "licensed"
        adminUsername = "operator"
        windowsConfiguration = {
          provisionVMAgent = true
        }
      }
      storageProfile = {
        imageReference = {
          publisher = "MicrosoftWindowsServer"
          offer     = "WindowsServer"
          sku       = "2022-datacenter-azure-edition"
          version   = "latest"
        }
        osDisk = {
          createOption = "FromImage"
          diskSizeGB   = 128
          managedDisk = {
            storageAccountType = "StandardSSD_LRS"
          }
        }
      }
      licenseType = "Windows_Server"
    }
  }
}

# The publisher of the image tells that it is Windows.
resource "azapi_resource" "by_image" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "by_image"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "by-image"
        adminUsername = "operator"
      }
      storageProfile = {
        imageReference = {
          publisher = "MicrosoftWindowsServer"
          offer     = "WindowsServer"
          sku       = "2022-datacenter-azure-edition"
          version   = "latest"
        }
        osDisk = {
          createOption = "FromImage"
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
    }
  }
}

resource "azapi_resource" "by_disk" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "by_disk"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "by-disk"
        adminUsername = "operator"
      }
      storageProfile = {
        imageReference = {
          id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/galleries/images/images/base"
        }
        osDisk = {
          createOption = "FromImage"
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
          osType = "Linux"
        }
      }
    }
  }
}

resource "azapi_resource" "batch" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "batch"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "batch"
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
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
      priority       = "Spot"
      evictionPolicy = "Deallocate"
      billingProfile = {
        maxPrice = -1
      }
    }
  }
}

resource "azapi_resource" "scratch" {
  type      = "Microsoft.Compute/virtualMachines@2019-03-01"
  name      = "scratch"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "scratch"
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
          diskSizeGB   = 30
          managedDisk = {
            storageAccountType = "Standard_LRS"
          }
          diffDiskSettings = {
            option = "Local"
          }
        }
      }
    }
  }
}

# The body makes a disk of its own, which is no resource of the plan.
resource "azapi_resource" "made_disks" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "made_disks"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "made-disks"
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
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
        dataDisks = [
          {
            lun          = 0
            createOption = "Empty"
            diskSizeGB   = 512
            managedDisk = {
              storageAccountType = "Premium_LRS"
            }
          },
        ]
      }
      additionalCapabilities = {
        ultraSSDEnabled = true
      }
    }
  }
}

resource "azapi_resource" "ultra_ready" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "ultra_ready"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "ultra-ready"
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
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
      additionalCapabilities = {
        ultraSSDEnabled = true
      }
    }
  }
}

# Its OS disk was made before.
resource "azapi_resource" "attached" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "attached"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      storageProfile = {
        imageReference = null
        osDisk = {
          createOption = "Attach"
          osType       = "Linux"
          managedDisk = {
            id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/disks/old"
          }
        }
      }
    }
  }
}

# Azure charges the host.
resource "azapi_resource" "hosted" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "hosted"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "hosted"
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
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
      host = {
        id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/hostGroups/group/hosts/one"
      }
    }
  }
}

# Azure picks the kind and the size of its OS disk.
resource "azapi_resource" "bare_disk" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "bare_disk"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "bare-disk"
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
        }
      }
    }
  }
}

# Nothing tells the system.
resource "azapi_resource" "unsaid" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "unsaid"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "unsaid"
        adminUsername = "operator"
      }
      storageProfile = {
        imageReference = {
          id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/galleries/images/images/base"
        }
        osDisk = {
          createOption = "FromImage"
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
    }
  }
}

resource "azapi_resource" "system_later" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "system_later"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "system-later"
        adminUsername = "operator"
      }
      storageProfile = {
        imageReference = {
          publisher = data.azapi_resource.shared.output.publisher
          offer     = "server"
          sku       = "1"
          version   = "latest"
        }
        osDisk = {
          createOption = "FromImage"
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
    }
  }
}

resource "azapi_resource" "size_later" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "size_later"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = data.azapi_resource.shared.output.size
      }
      osProfile = {
        computerName  = "size-later"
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
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
    }
  }
}

resource "azapi_resource" "disks_later" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "disks_later"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "disks-later"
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
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
        dataDisks = data.azapi_resource.shared.output.disks
      }
    }
  }
}

resource "azapi_resource" "database" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "database"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D4s_v5"
      }
      osProfile = {
        computerName  = "database"
        adminUsername = "operator"
        windowsConfiguration = {
          provisionVMAgent = true
        }
      }
      storageProfile = {
        imageReference = {
          publisher = "MicrosoftSQLServer"
          offer     = "sql2022-ws2022"
          sku       = "standard-gen2"
          version   = "latest"
        }
        osDisk = {
          createOption = "FromImage"
          diskSizeGB   = 64
          managedDisk = {
            storageAccountType = "Premium_LRS"
          }
        }
      }
    }
  }
}

# It brings its own licence of SQL Server.
resource "azapi_resource" "database_sql" {
  type      = "Microsoft.SqlVirtualMachine/sqlVirtualMachines@2023-10-01"
  name      = "database"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      virtualMachineResourceId = azapi_resource.database.id
      sqlServerLicenseType     = "AHUB"
    }
  }
}
