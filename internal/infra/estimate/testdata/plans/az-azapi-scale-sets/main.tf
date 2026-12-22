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

resource "azapi_resource" "net" {
  type      = "Microsoft.Network/virtualNetworks@2024-05-01"
  name      = "main"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      addressSpace = {
        addressPrefixes = ["10.0.0.0/16"]
      }
    }
  }
}

resource "azapi_resource" "private" {
  type      = "Microsoft.Network/virtualNetworks/subnets@2024-05-01"
  name      = "private"
  parent_id = azapi_resource.net.id
  body = {
    properties = {
      addressPrefix = "10.0.1.0/24"
    }
  }
}

resource "azapi_resource" "web" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "web"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_D2s_v5"
      tier     = "Standard"
      capacity = 3
    }
    properties = {
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "web"
          adminUsername      = "operator"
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
              diskSizeGB   = 128
              managedDisk = {
                storageAccountType = "Premium_LRS"
              }
            },
          ]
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
                      primary = true
                      subnet = {
                        id = azapi_resource.private.id
                      }
                    }
                  },
                ]
              }
            },
          ]
        }
      }
      orchestrationMode = "Uniform"
    }
  }
}

# Azure takes the numbers of instances as texts.
resource "azapi_resource" "web_scale" {
  type      = "Microsoft.Insights/autoscaleSettings@2022-10-01"
  name      = "web"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      enabled           = true
      targetResourceUri = azapi_resource.web.id
      profiles = [
        {
          name = "usual"
          capacity = {
            default = "4"
            minimum = "2"
            maximum = "10"
          }
          rules = []
        },
      ]
    }
  }
}

# No orchestration mode is a uniform one.
resource "azapi_resource" "desk" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2019-03-01"
  name      = "desk"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_D4s_v5"
      tier     = "Standard"
      capacity = 2
    }
    properties = {
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "desk"
          adminUsername      = "operator"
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
                      primary = true
                      subnet = {
                        id = azapi_resource.private.id
                      }
                    }
                  },
                ]
              }
            },
          ]
        }
        licenseType = "Windows_Server"
      }
    }
  }
}

resource "azapi_resource" "jobs" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "jobs"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_D2s_v5"
      tier     = "Standard"
      capacity = 2
    }
    properties = {
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "jobs"
          adminUsername      = "operator"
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
                      primary = true
                      subnet = {
                        id = azapi_resource.private.id
                      }
                      publicIPAddressConfiguration = {
                        name = "out"
                        sku = {
                          name = "Standard"
                          tier = "Regional"
                        }
                        properties = {
                          idleTimeoutInMinutes = 4
                        }
                      }
                    }
                  },
                ]
              }
            },
          ]
        }
        priority       = "Spot"
        evictionPolicy = "Delete"
      }
      orchestrationMode        = "Flexible"
      platformFaultDomainCount = 1
    }
  }
}

resource "azapi_resource" "reports" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "reports"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_D4s_v5"
      tier     = "Standard"
      capacity = 1
    }
    properties = {
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "reports"
          adminUsername      = "operator"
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
            diskSizeGB   = 64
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
                      primary = true
                      subnet = {
                        id = azapi_resource.private.id
                      }
                    }
                  },
                ]
              }
            },
          ]
        }
      }
      orchestrationMode        = "Flexible"
      platformFaultDomainCount = 1
    }
  }
}

resource "azapi_resource" "mixed" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "mixed"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_D2s_v5"
      tier     = "Standard"
      capacity = 4
    }
    properties = {
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "mixed"
          adminUsername      = "operator"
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
                      primary = true
                      subnet = {
                        id = azapi_resource.private.id
                      }
                    }
                  },
                ]
              }
            },
          ]
        }
        priority = "Spot"
      }
      priorityMixPolicy = {
        baseRegularPriorityCount           = 1
        regularPriorityPercentageAboveBase = 50
      }
      orchestrationMode        = "Flexible"
      platformFaultDomainCount = 1
    }
  }
}

# Each VM joins it by itself.
resource "azapi_resource" "empty" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "empty"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      orchestrationMode        = "Flexible"
      platformFaultDomainCount = 1
    }
  }
}

# A flexible scale set states Windows in its osProfile alone.
resource "azapi_resource" "unsaid" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "unsaid"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_D2s_v5"
      tier     = "Standard"
      capacity = 2
    }
    properties = {
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "unsaid"
          adminUsername      = "operator"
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
                      primary = true
                      subnet = {
                        id = azapi_resource.private.id
                      }
                    }
                  },
                ]
              }
            },
          ]
        }
      }
      orchestrationMode        = "Flexible"
      platformFaultDomainCount = 1
    }
  }
}

# Azure charges the hosts.
resource "azapi_resource" "hosted" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "hosted"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_D2s_v5"
      tier     = "Standard"
      capacity = 2
    }
    properties = {
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "hosted"
          adminUsername      = "operator"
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
                      primary = true
                      subnet = {
                        id = azapi_resource.private.id
                      }
                    }
                  },
                ]
              }
            },
          ]
        }
      }
      hostGroup = {
        id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/hostGroups/group"
      }
      orchestrationMode = "Uniform"
    }
  }
}

resource "azapi_resource" "hosted_flexible" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "hosted_flexible"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_D2s_v5"
      tier     = "Standard"
      capacity = 2
    }
    properties = {
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "hosted-fl"
          adminUsername      = "operator"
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
                      primary = true
                      subnet = {
                        id = azapi_resource.private.id
                      }
                    }
                  },
                ]
              }
            },
          ]
        }
      }
      hostGroup = {
        id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/hostGroups/group"
      }
      orchestrationMode        = "Flexible"
      platformFaultDomainCount = 1
    }
  }
}

resource "azapi_resource" "size_later" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "size_later"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = data.azapi_resource.shared.output.size
      tier     = "Standard"
      capacity = 2
    }
    properties = {
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "size-late"
          adminUsername      = "operator"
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
                      primary = true
                      subnet = {
                        id = azapi_resource.private.id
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

resource "azapi_resource" "count_later" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "count_later"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_D2s_v5"
      tier     = "Standard"
      capacity = data.azapi_resource.shared.output.count
    }
    properties = {
      virtualMachineProfile = {
        osProfile = {
          computerNamePrefix = "count-lat"
          adminUsername      = "operator"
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
                      primary = true
                      subnet = {
                        id = azapi_resource.private.id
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

resource "azapi_resource" "profile_later" {
  type      = "Microsoft.Compute/virtualMachineScaleSets@2024-07-01"
  name      = "profile_later"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_D2s_v5"
      capacity = 2
    }
    properties = {
      virtualMachineProfile = data.azapi_resource.shared.output.profile
    }
  }
}
