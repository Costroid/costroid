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
  type     = "Microsoft.Resources/resourceGroups@2024-03-01"
  name     = "example"
  location = "westeurope"
}

resource "azapi_resource" "group" {
  type      = "Microsoft.Compute/hostGroups@2024-11-01"
  name      = "group"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    zones = ["1"]
    properties = {
      platformFaultDomainCount  = 1
      supportAutomaticPlacement = true
    }
  }
}

# Azure takes the name of a SKU in any case.
resource "azapi_resource" "host" {
  type      = "Microsoft.Compute/hostGroups/hosts@2024-11-01"
  name      = "host"
  parent_id = azapi_resource.group.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Dsv6-Type1"
    }
    properties = {
      platformFaultDomain = 0
      licenseType         = "Windows_Server_Hybrid"
    }
  }
}

# A SKU the price list does not hold.
resource "azapi_resource" "unpriced" {
  type      = "Microsoft.Compute/hostGroups/hosts@2024-11-01"
  name      = "unpriced"
  parent_id = azapi_resource.group.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "DSv3-Type1"
    }
    properties = {
      platformFaultDomain = 0
    }
  }
}

resource "azapi_resource" "placed" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "placed"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "placed"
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
        id = azapi_resource.host.id
      }
    }
  }
}

# The host brings the licence of Windows.
resource "azapi_resource" "office" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "office"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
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
      host = {
        id = azapi_resource.host.id
      }
    }
  }
}

# Azure picks the host.
resource "azapi_resource" "grouped" {
  type      = "Microsoft.Compute/virtualMachines@2024-11-01"
  name      = "grouped"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      hardwareProfile = {
        vmSize = "Standard_D2s_v5"
      }
      osProfile = {
        computerName  = "grouped"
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
      hostGroup = {
        id = azapi_resource.group.id
      }
    }
  }
}

resource "azapi_resource" "rules" {
  type      = "Microsoft.AlertsManagement/prometheusRuleGroups@2023-03-01"
  name      = "rules"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      enabled  = true
      interval = "PT1M"
      scopes   = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Monitor/accounts/example"]
      rules = [
        {
          record     = "job:requests:rate5m"
          expression = "sum by (job) (rate(requests_total[5m]))"
        },
      ]
    }
  }
}

resource "azapi_resource" "resting" {
  type      = "Microsoft.AlertsManagement/prometheusRuleGroups@2023-03-01"
  name      = "resting"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      enabled = false
      scopes  = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Monitor/accounts/example"]
      rules = [
        {
          alert      = "Down"
          expression = "up == 0"
        },
      ]
    }
  }
}

resource "azapi_resource" "policy" {
  type      = "Microsoft.Network/dnsResolverPolicies@2025-05-01"
  name      = "policy"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {}
  }
}

resource "azapi_resource" "blocked" {
  type      = "Microsoft.Network/dnsResolverDomainLists@2025-05-01"
  name      = "blocked"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      domains = ["malicious.contoso.com.", "exploit.adatum.com."]
    }
  }
}

resource "azapi_resource" "block" {
  type      = "Microsoft.Network/dnsResolverPolicies/dnsSecurityRules@2025-05-01"
  name      = "block"
  parent_id = azapi_resource.policy.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      priority = 100
      action = {
        actionType = "Block"
      }
      dnsResolverDomainLists = [
        {
          id = azapi_resource.blocked.id
        },
      ]
      dnsSecurityRuleState = "Enabled"
    }
  }
}

resource "azapi_resource" "to_net" {
  type      = "Microsoft.Network/dnsResolverPolicies/virtualNetworkLinks@2025-05-01"
  name      = "to_net"
  parent_id = azapi_resource.policy.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      virtualNetwork = {
        id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example"
      }
    }
  }
}
