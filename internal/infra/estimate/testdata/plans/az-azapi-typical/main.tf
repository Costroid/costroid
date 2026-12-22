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

resource "azapi_resource" "hub" {
  type      = "Microsoft.Network/virtualNetworks@2024-05-01"
  name      = "hub"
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

resource "azapi_resource" "spoke" {
  type      = "Microsoft.Network/virtualNetworks@2024-05-01"
  name      = "spoke"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      addressSpace = {
        addressPrefixes = ["10.1.0.0/16"]
      }
    }
  }
}

resource "azapi_resource" "north" {
  type      = "Microsoft.Network/virtualNetworks@2024-05-01"
  name      = "north"
  parent_id = azapi_resource.main.id
  location  = "North Europe"
  body = {
    properties = {
      addressSpace = {
        addressPrefixes = ["10.2.0.0/16"]
      }
    }
  }
}

resource "azapi_resource" "private" {
  type      = "Microsoft.Network/virtualNetworks/subnets@2024-05-01"
  name      = "private"
  parent_id = azapi_resource.hub.id
  body = {
    properties = {
      addressPrefix = "10.0.1.0/24"
    }
  }
}

resource "azapi_resource" "hub_to_spoke" {
  type      = "Microsoft.Network/virtualNetworks/virtualNetworkPeerings@2024-07-01"
  name      = "to-spoke"
  parent_id = azapi_resource.hub.id
  body = {
    properties = {
      remoteVirtualNetwork = {
        id = azapi_resource.spoke.id
      }
      allowForwardedTraffic = true
    }
  }
}

# The network at the other end is the one the first half is of.
resource "azapi_resource" "spoke_to_hub" {
  type      = "Microsoft.Network/virtualNetworks/virtualNetworkPeerings@2024-07-01"
  name      = "to-hub"
  parent_id = azapi_resource.spoke.id
  body = {
    properties = {
      remoteVirtualNetwork = {
        id = azapi_resource.hub_to_spoke.parent_id
      }
    }
  }
}

resource "azapi_resource" "hub_to_north" {
  type      = "Microsoft.Network/virtualNetworks/virtualNetworkPeerings@2024-07-01"
  name      = "to-north"
  parent_id = azapi_resource.hub.id
  body = {
    properties = {
      remoteVirtualNetwork = {
        id = azapi_resource.north.id
      }
    }
  }
}

resource "azapi_resource" "firewall" {
  type      = "Microsoft.Network/publicIPAddresses@2024-05-01"
  name      = "firewall"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard"
      tier = "Regional"
    }
    properties = {
      publicIPAllocationMethod = "Static"
      publicIPAddressVersion   = "IPv4"
    }
  }
}

resource "azapi_resource" "egress" {
  type      = "Microsoft.Network/publicIPAddresses@2024-05-01"
  name      = "egress"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard"
      tier = "Regional"
    }
    properties = {
      publicIPAllocationMethod = "Static"
      publicIPAddressVersion   = "IPv4"
    }
  }
}

resource "azapi_resource" "policy" {
  type      = "Microsoft.Network/firewallPolicies@2024-05-01"
  name      = "policy"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = {
        tier = "Standard"
      }
    }
  }
}

resource "azapi_resource" "edge" {
  type      = "Microsoft.Network/azureFirewalls@2024-05-01"
  name      = "edge"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    zones = ["1", "2", "3"]
    properties = {
      sku = {
        name = "AZFW_VNet"
        tier = "Standard"
      }
      firewallPolicy = {
        id = azapi_resource.policy.id
      }
      ipConfigurations = [
        {
          name = "edge"
          properties = {
            publicIPAddress = {
              id = azapi_resource.firewall.id
            }
            subnet = {
              id = azapi_resource.private.id
            }
          }
        },
      ]
    }
  }
}

resource "azapi_resource" "nat" {
  type      = "Microsoft.Network/natGateways@2024-07-01"
  name      = "nat"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "StandardV2"
    }
    properties = {
      publicIpAddresses = [
        {
          id = azapi_resource.egress.id
        },
      ]
    }
  }
}

resource "azapi_resource" "logs" {
  type      = "Microsoft.OperationalInsights/workspaces@2023-09-01"
  name      = "logs"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = {
        name = "PerGB2018"
      }
      retentionInDays = 90
    }
  }
}

resource "azapi_resource" "kept" {
  type      = "Microsoft.Storage/storageAccounts@2024-01-01"
  name      = "examplekept"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "StorageV2"
    sku = {
      name = "Standard_ZRS"
    }
    properties = {
      accessTier               = "Cool"
      supportsHttpsTrafficOnly = true
    }
  }
}

resource "azapi_resource" "kept_blobs" {
  type      = "Microsoft.Storage/storageAccounts/blobServices@2024-01-01"
  name      = "default"
  parent_id = azapi_resource.kept.id
  body = {
    properties = {
      isVersioningEnabled = true
    }
  }
}

# It sets nothing a price reads.
resource "azapi_update_resource" "kept_encryption" {
  type        = "Microsoft.Storage/storageAccounts@2024-01-01"
  resource_id = azapi_resource.kept.id
  body = {
    properties = {
      encryption = {
        keySource                       = "Microsoft.Storage"
        requireInfrastructureEncryption = true
      }
    }
  }
}

resource "azapi_resource" "secrets" {
  type      = "Microsoft.KeyVault/vaults@2023-07-01"
  name      = "secrets"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      tenantId = "00000000-0000-0000-0000-000000000000"
      sku = {
        family = "A"
        name   = "Premium"
      }
      enableRbacAuthorization = true
    }
  }
}

resource "azapi_resource" "secrets_lock" {
  type      = "Microsoft.Authorization/locks@2020-05-01"
  name      = "secrets_lock"
  parent_id = azapi_resource.secrets.id
  body = {
    properties = {
      level = "CanNotDelete"
    }
  }
}

resource "azapi_resource" "secrets_reader" {
  type      = "Microsoft.Authorization/roleAssignments@2022-04-01"
  name      = "00000000-0000-0000-0000-000000000001"
  parent_id = azapi_resource.secrets.id
  body = {
    properties = {
      principalId      = "00000000-0000-0000-0000-000000000000"
      roleDefinitionId = "/providers/Microsoft.Authorization/roleDefinitions/4633458b-17de-408a-b874-0445c86b69e6"
    }
  }
}

resource "azapi_resource" "secrets_audit" {
  type      = "Microsoft.Insights/diagnosticSettings@2021-05-01-preview"
  name      = "secrets_audit"
  parent_id = azapi_resource.secrets.id
  body = {
    properties = {
      workspaceId                 = azapi_resource.logs.id
      storageAccountId            = azapi_resource.kept.id
      eventHubAuthorizationRuleId = null
      logs = [
        {
          categoryGroup = "audit"
          enabled       = true
        },
      ]
    }
  }
}

resource "azapi_resource" "secrets_private" {
  type      = "Microsoft.Network/privateEndpoints@2024-05-01"
  name      = "secrets_private"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      subnet = {
        id = azapi_resource.private.id
      }
      privateLinkServiceConnections = [
        {
          name = "vault"
          properties = {
            privateLinkServiceId = azapi_resource.secrets.id
            groupIds             = ["vault"]
          }
        },
      ]
    }
  }
}

resource "azapi_resource" "zone" {
  type      = "Microsoft.Network/privateDnsZones@2024-06-01"
  name      = "privatelink.vaultcore.azure.net"
  parent_id = azapi_resource.main.id
  location  = "global"
}

resource "azapi_resource" "zone_link" {
  type      = "Microsoft.Network/privateDnsZones/virtualNetworkLinks@2024-06-01"
  name      = "zone_link"
  parent_id = azapi_resource.zone.id
  location  = "global"
  body = {
    properties = {
      registrationEnabled = false
      virtualNetwork = {
        id = azapi_resource.hub.id
      }
    }
  }
}

resource "azapi_resource" "zone_group" {
  type      = "Microsoft.Network/privateEndpoints/privateDnsZoneGroups@2024-05-01"
  name      = "default"
  parent_id = azapi_resource.secrets_private.id
  body = {
    properties = {
      privateDnsZoneConfigs = [
        {
          name = "vault"
          properties = {
            privateDnsZoneId = azapi_resource.zone.id
          }
        },
      ]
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
      diskSizeGB = 200
      creationData = {
        createOption = "Empty"
      }
    }
  }
}

# Azure reads the SKU in any case.
resource "azapi_resource" "jump" {
  type      = "Microsoft.Network/bastionHosts@2024-05-01"
  name      = "jump"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "standard"
    }
    properties = {
      scaleUnits = 4
    }
  }
}

# An empty deployment, as Microsoft's modules make to count their use.
resource "azapi_resource" "use" {
  type      = "Microsoft.Resources/deployments@2025-04-01"
  name      = "use"
  parent_id = "/subscriptions/00000000-0000-0000-0000-000000000000"
  location  = azapi_resource.main.location
  body = {
    properties = {
      mode = "Incremental"
      template = {
        "$schema"      = "https://schema.management.azure.com/schemas/2018-05-01/subscriptionDeploymentTemplate.json#"
        contentVersion = "1.0.0.0"
        resources      = []
      }
    }
  }
}
