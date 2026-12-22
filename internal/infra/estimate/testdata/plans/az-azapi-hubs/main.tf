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

resource "azapi_resource" "wan" {
  type      = "Microsoft.Network/virtualWans@2024-05-01"
  name      = "example-wan"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      type = "Standard"
    }
  }
}

resource "azapi_resource" "hub" {
  type      = "Microsoft.Network/virtualHubs@2024-05-01"
  name      = "example-hub"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      addressPrefix = "10.0.0.0/23"
      virtualWan = {
        id = azapi_resource.wan.id
      }
      virtualRouterAutoScaleConfiguration = {
        minCapacity = 3
      }
    }
  }
}

# A hub of no virtual WAN is a route server.
resource "azapi_resource" "route_server" {
  type      = "Microsoft.Network/virtualHubs@2024-05-01"
  name      = "example-route-server"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = "Standard"
      virtualRouterAutoScaleConfiguration = {
        minCapacity = 4
      }
    }
  }
}

# The branch in the body is charged by the hour, as one of its own is.
resource "azapi_resource" "vpn" {
  type      = "Microsoft.Network/vpnGateways@2024-05-01"
  name      = "example-vpn"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      virtualHub = {
        id = azapi_resource.hub.id
      }
      vpnGatewayScaleUnit = 2
      connections = [
        {
          name = "office"
          properties = {
            remoteVpnSite = {
              id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/vpnSites/office"
            }
          }
        },
      ]
    }
  }
}

resource "azapi_resource" "branch" {
  type      = "Microsoft.Network/vpnGateways/vpnConnections@2024-05-01"
  name      = "branch"
  parent_id = azapi_resource.vpn.id
  body = {
    properties = {
      remoteVpnSite = {
        id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/vpnSites/branch"
      }
    }
  }
}

resource "azapi_resource" "express" {
  type      = "Microsoft.Network/expressRouteGateways@2024-05-01"
  name      = "example-express"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      virtualHub = {
        id = azapi_resource.hub.id
      }
      autoScaleConfiguration = {
        bounds = {
          min = 1
          max = 2
        }
      }
      expressRouteConnections = [
        {
          name = "office"
          properties = {
            expressRouteCircuitPeering = {
              id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/expressRouteCircuits/office/peerings/AzurePrivatePeering"
            }
          }
        },
      ]
    }
  }
}

resource "azapi_resource" "circuit" {
  type      = "Microsoft.Network/expressRouteCircuits@2024-05-01"
  name      = "example-circuit"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name   = "Standard_MeteredData"
      tier   = "Standard"
      family = "MeteredData"
    }
    properties = {
      serviceProviderProperties = {
        serviceProviderName = "Equinix"
        peeringLocation     = "Amsterdam"
        bandwidthInMbps     = 50
      }
    }
  }
}

resource "azapi_resource" "prefix" {
  type      = "Microsoft.Network/publicIPPrefixes@2024-05-01"
  name      = "example-prefix"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard"
    }
    properties = {
      prefixLength = 30
    }
  }
}

resource "azapi_resource" "watcher" {
  type      = "Microsoft.Network/networkWatchers@2024-05-01"
  name      = "example-watcher"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
    }
  }
}

# The body says which group is disabled, where azurerm says which is enabled.
resource "azapi_resource" "reach" {
  type      = "Microsoft.Network/networkWatchers/connectionMonitors@2024-05-01"
  name      = "reach"
  parent_id = azapi_resource.watcher.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      endpoints = [
        {
          name       = "vm"
          resourceId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Compute/virtualMachines/probe"
        },
        {
          name    = "site"
          address = "example.com"
        },
      ]
      testConfigurations = [
        {
          name             = "https"
          protocol         = "Tcp"
          testFrequencySec = 60
        },
      ]
      testGroups = [
        {
          name               = "on"
          disable            = false
          sources            = ["vm"]
          destinations       = ["site"]
          testConfigurations = ["https"]
        },
        {
          name               = "off"
          disable            = true
          sources            = ["vm"]
          destinations       = ["site"]
          testConfigurations = ["https"]
        },
      ]
    }
  }
}

resource "azapi_resource" "servers" {
  type      = "Microsoft.Network/virtualHubs@2024-05-01"
  name      = "example-servers"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = "Standard"
    }
  }
}

resource "azapi_resource" "basic_wan" {
  type      = "Microsoft.Network/virtualWans@2024-05-01"
  name      = "example-basic"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      type = "Basic"
    }
  }
}

# A hub starts with two routing units when its body states none.
resource "azapi_resource" "small_hub" {
  type      = "Microsoft.Network/virtualHubs@2024-05-01"
  name      = "example-small-hub"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      addressPrefix = "10.2.0.0/23"
      virtualWan = {
        id = azapi_resource.wan.id
      }
    }
  }
}

# A hub of a Basic virtual WAN costs nothing.
resource "azapi_resource" "basic_hub" {
  type      = "Microsoft.Network/virtualHubs@2024-05-01"
  name      = "example-basic-hub"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      addressPrefix = "10.1.0.0/23"
      virtualWan = {
        id = azapi_resource.basic_wan.id
      }
    }
  }
}

resource "azapi_resource" "partner" {
  type      = "Microsoft.Network/securityPartnerProviders@2024-05-01"
  name      = "example-partner"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      securityProviderName = "ZScaler"
      virtualHub = {
        id = azapi_resource.hub.id
      }
    }
  }
}

resource "azapi_resource" "spoke" {
  type      = "Microsoft.Network/virtualNetworks@2024-05-01"
  name      = "example-spoke"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      addressSpace = {
        addressPrefixes = ["10.2.0.0/16"]
      }
    }
  }
}

resource "azapi_resource" "to_spoke" {
  type      = "Microsoft.Network/virtualHubs/hubVirtualNetworkConnections@2024-05-01"
  name      = "to-spoke"
  parent_id = azapi_resource.hub.id
  body = {
    properties = {
      remoteVirtualNetwork = {
        id = azapi_resource.spoke.id
      }
    }
  }
}

resource "azapi_resource" "port" {
  type      = "Microsoft.Network/expressRoutePorts@2024-05-01"
  name      = "example-port"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      peeringLocation = "Equinix-Seattle-SE2"
      bandwidthInGbps = 10
      encapsulation   = "Dot1Q"
    }
  }
}

# The logs of a security group have a price of their own.
resource "azapi_resource" "old_flows" {
  type      = "Microsoft.Network/networkWatchers/flowLogs@2024-05-01"
  name      = "old-flows"
  parent_id = azapi_resource.watcher.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      enabled          = true
      targetResourceId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/networkSecurityGroups/spoke"
      storageId        = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Storage/storageAccounts/flows"
    }
  }
}

resource "azapi_resource" "flows" {
  type      = "Microsoft.Network/networkWatchers/flowLogs@2024-05-01"
  name      = "flows"
  parent_id = azapi_resource.watcher.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      enabled          = true
      targetResourceId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/virtualNetworks/spoke"
      storageId        = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Storage/storageAccounts/flows"
      flowAnalyticsConfiguration = {
        networkWatcherFlowAnalyticsConfiguration = {
          enabled             = true
          workspaceResourceId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.OperationalInsights/workspaces/logs"
        }
      }
    }
  }
}
