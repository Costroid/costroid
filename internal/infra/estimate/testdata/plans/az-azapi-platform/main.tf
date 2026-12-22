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

# A disk size of 0 is the size AKS gives the VM.
resource "azapi_resource" "cluster" {
  type      = "Microsoft.ContainerService/managedClusters@2025-05-01"
  name      = "example-cluster"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Base"
      tier = "Standard"
    }
    properties = {
      dnsPrefix = "example"
      agentPoolProfiles = [
        {
          name         = "system"
          mode         = "System"
          count        = 3
          vmSize       = "Standard_D4s_v5"
          osDiskType   = "Managed"
          osDiskSizeGB = 0
        },
      ]
      networkProfile = {
        networkPlugin   = "azure"
        outboundType    = "loadBalancer"
        loadBalancerSku = "standard"
        loadBalancerProfile = {
          managedOutboundIPs = {
            count = 2
          }
        }
      }
    }
  }
}

resource "azapi_resource" "windows" {
  type      = "Microsoft.ContainerService/managedClusters/agentPools@2025-05-01"
  name      = "win"
  parent_id = azapi_resource.cluster.id
  body = {
    properties = {
      count              = 2
      vmSize             = "Standard_D4s_v5"
      osType             = "Windows"
      osDiskType         = "Ephemeral"
      enableNodePublicIP = true
    }
  }
}

# Azure chooses the type of the OS disk, as the body states none.
resource "azapi_resource" "spot" {
  type      = "Microsoft.ContainerService/managedClusters/agentPools@2025-05-01"
  name      = "spot"
  parent_id = azapi_resource.cluster.id
  body = {
    properties = {
      enableAutoScaling = true
      minCount          = 1
      maxCount          = 5
      vmSize            = "Standard_D2s_v5"
      scaleSetPriority  = "Spot"
    }
  }
}

# A pool of several sizes is not read yet.
resource "azapi_resource" "sizes" {
  type      = "Microsoft.ContainerService/managedClusters/agentPools@2025-05-01"
  name      = "sizes"
  parent_id = azapi_resource.cluster.id
  body = {
    properties = {
      type = "VirtualMachines"
      virtualMachinesProfile = {
        scale = {
          manual = [
            {
              size  = "Standard_D2s_v5"
              count = 2
            },
          ]
        }
      }
    }
  }
}

# The first pool is priced, and the second named.
resource "azapi_resource" "inline" {
  type      = "Microsoft.ContainerService/managedClusters@2025-05-01"
  name      = "example-inline"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      dnsPrefix = "inline"
      agentPoolProfiles = [
        {
          name         = "system"
          mode         = "System"
          vmSize       = "Standard_D2s_v5"
          osDiskType   = "Managed"
          osDiskSizeGB = 64
        },
        {
          name       = "user"
          mode       = "User"
          count      = 2
          vmSize     = "Standard_D4s_v5"
          osDiskType = "Managed"
        },
      ]
      nodeProvisioningProfile = {
        mode = "Auto"
      }
      networkProfile = {
        outboundType = "userDefinedRouting"
      }
    }
  }
}

resource "azapi_resource" "automatic" {
  type      = "Microsoft.ContainerService/managedClusters@2025-05-01"
  name      = "example-automatic"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Automatic"
      tier = "Standard"
    }
    properties = {
      dnsPrefix = "automatic"
    }
  }
}

resource "azapi_resource" "gateway" {
  type      = "Microsoft.Network/applicationGateways@2024-05-01"
  name      = "example-gateway"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = {
        name = "WAF_v2"
        tier = "WAF_v2"
      }
      autoscaleConfiguration = {
        minCapacity = 2
        maxCapacity = 10
      }
    }
  }
}

resource "azapi_resource" "small_gateway" {
  type      = "Microsoft.Network/applicationGateways@2024-05-01"
  name      = "example-small-gateway"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = {
        name     = "Standard_v2"
        tier     = "Standard_v2"
        capacity = 1
      }
    }
  }
}
