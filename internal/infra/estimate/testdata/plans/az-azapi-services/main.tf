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

resource "azapi_resource" "gateways" {
  type      = "Microsoft.Network/virtualNetworks/subnets@2024-05-01"
  name      = "gateways"
  parent_id = azapi_resource.net.id
  body = {
    properties = {
      addressPrefix = "10.0.255.0/27"
    }
  }
}

resource "azapi_resource" "vpn" {
  type      = "Microsoft.Network/publicIPAddresses@2024-05-01"
  name      = "vpn"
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

resource "azapi_resource" "site" {
  type      = "Microsoft.Network/virtualNetworkGateways@2024-05-01"
  name      = "site"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      gatewayType = "Vpn"
      vpnType     = "RouteBased"
      sku = {
        name = "VpnGw2AZ"
        tier = "VpnGw2AZ"
      }
      vpnClientConfiguration = {
        vpnClientAddressPool = {
          addressPrefixes = ["172.16.0.0/24"]
        }
      }
      ipConfigurations = [
        {
          name = "main"
          properties = {
            publicIPAddress = {
              id = azapi_resource.vpn.id
            }
            subnet = {
              id = azapi_resource.gateways.id
            }
          }
        },
      ]
    }
  }
}

resource "azapi_resource" "office" {
  type      = "Microsoft.Network/localNetworkGateways@2024-05-01"
  name      = "office"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      gatewayIpAddress = "203.0.113.10"
      localNetworkAddressSpace = {
        addressPrefixes = ["192.168.0.0/16"]
      }
    }
  }
}

resource "azapi_resource" "to_office" {
  type      = "Microsoft.Network/connections@2024-05-01"
  name      = "to_office"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      connectionType = "IPsec"
      virtualNetworkGateway1 = {
        id         = azapi_resource.site.id
        properties = {}
      }
      localNetworkGateway2 = {
        id         = azapi_resource.office.id
        properties = {}
      }
    }
  }
}

resource "azapi_resource" "circuit" {
  type      = "Microsoft.Network/virtualNetworkGateways@2024-05-01"
  name      = "circuit"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      gatewayType = "ExpressRoute"
      sku = {
        name = "ErGwScale"
        tier = "ErGwScale"
      }
      autoScaleConfiguration = {
        bounds = {
          min = 2
          max = 4
        }
      }
    }
  }
}

resource "azapi_resource" "world" {
  type      = "Microsoft.Network/trafficManagerProfiles@2022-04-01"
  name      = "world"
  parent_id = azapi_resource.main.id
  location  = "global"
  body = {
    properties = {
      profileStatus        = "Enabled"
      trafficRoutingMethod = "Performance"
      dnsConfig = {
        relativeName = "example"
        ttl          = 60
      }
      monitorConfig = {
        protocol          = "HTTPS"
        port              = 443
        path              = "/"
        intervalInSeconds = 30
      }
    }
  }
}

resource "azapi_resource" "elsewhere" {
  type      = "Microsoft.Network/trafficManagerProfiles/externalEndpoints@2022-04-01"
  name      = "elsewhere"
  parent_id = azapi_resource.world.id
  body = {
    properties = {
      target           = "www.example.com"
      endpointStatus   = "Enabled"
      endpointLocation = "West Europe"
    }
  }
}

resource "azapi_resource" "resting" {
  type      = "Microsoft.Network/trafficManagerProfiles/externalEndpoints@2022-04-01"
  name      = "resting"
  parent_id = azapi_resource.world.id
  body = {
    properties = {
      target         = "old.example.com"
      endpointStatus = "Disabled"
    }
  }
}

# Its endpoint is in its body.
resource "azapi_resource" "inline" {
  type      = "Microsoft.Network/trafficManagerProfiles@2022-04-01"
  name      = "inline"
  parent_id = azapi_resource.main.id
  location  = "global"
  body = {
    properties = {
      trafficRoutingMethod = "Priority"
      dnsConfig = {
        relativeName = "example-inline"
        ttl          = 60
      }
      monitorConfig = {
        protocol = "HTTP"
        port     = 80
        path     = "/"
      }
      endpoints = [
        {
          name = "one"
          type = "Microsoft.Network/trafficManagerProfiles/externalEndpoints"
          properties = {
            target = "one.example.com"
          }
        },
      ]
    }
  }
}

resource "azapi_resource" "people" {
  type      = "Microsoft.Insights/actionGroups@2023-01-01"
  name      = "people"
  parent_id = azapi_resource.main.id
  location  = "global"
  body = {
    properties = {
      enabled        = true
      groupShortName = "people"
      emailReceivers = [
        {
          name         = "team"
          emailAddress = "team@example.com"
        },
      ]
      smsReceivers = []
      webhookReceivers = [
        {
          name       = "open"
          serviceUri = "https://example.com/hook"
          useAadAuth = false
        },
      ]
    }
  }
}

resource "azapi_resource" "cpu" {
  type      = "Microsoft.Insights/metricAlerts@2018-03-01"
  name      = "cpu"
  parent_id = azapi_resource.main.id
  location  = "global"
  body = {
    properties = {
      enabled             = true
      severity            = 2
      scopes              = [azapi_resource.site.id]
      evaluationFrequency = "PT5M"
      windowSize          = "PT5M"
      criteria = {
        "odata.type" = "Microsoft.Azure.Monitor.MultipleResourceMultipleMetricCriteria"
        allOf = [
          {
            name            = "high"
            criterionType   = "StaticThresholdCriterion"
            metricName      = "AverageBandwidth"
            operator        = "GreaterThan"
            threshold       = 1000000
            timeAggregation = "Average"
          },
          {
            name             = "odd"
            criterionType    = "DynamicThresholdCriterion"
            metricName       = "TunnelIngressBytes"
            operator         = "GreaterOrLessThan"
            alertSensitivity = "Medium"
            failingPeriods = {
              numberOfEvaluationPeriods = 4
              minFailingPeriodsToAlert  = 4
            }
            timeAggregation = "Total"
            dimensions      = []
          },
        ]
      }
      actions = [
        {
          actionGroupId = azapi_resource.people.id
        },
      ]
    }
  }
}

resource "azapi_resource" "query" {
  type      = "Microsoft.Insights/metricAlerts@2026-01-01"
  name      = "query"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      enabled             = true
      severity            = 3
      scopes              = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Monitor/accounts/example"]
      evaluationFrequency = "PT1M"
      criteria = {
        "odata.type" = "Microsoft.Azure.Monitor.PromQLCriteria"
        allOf = [
          {
            criterionType = "StaticThresholdCriterion"
            name          = "errors"
            query         = "sum(rate(errors_total[5m])) > 1"
          },
        ]
      }
    }
  }
}

resource "azapi_resource" "files" {
  type      = "Microsoft.NetApp/netAppAccounts@2025-06-01"
  name      = "files"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {}
  }
}

resource "azapi_resource" "pool" {
  type      = "Microsoft.NetApp/netAppAccounts/capacityPools@2025-06-01"
  name      = "pool"
  parent_id = azapi_resource.files.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      serviceLevel = "Premium"
      size         = 4398046511104
      qosType      = "Auto"
    }
  }
}

# The least size of a pool is half a TiB.
resource "azapi_resource" "pool_small" {
  type      = "Microsoft.NetApp/netAppAccounts/capacityPools@2025-06-01"
  name      = "pool_small"
  parent_id = azapi_resource.files.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      serviceLevel = "Standard"
      size         = 549755813888
    }
  }
}

resource "azapi_resource" "lake" {
  type      = "Microsoft.Databricks/workspaces@2024-05-01"
  name      = "lake"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Premium"
    }
    properties = {
      managedResourceGroupId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example-lake"
      enhancedSecurityCompliance = {
        complianceSecurityProfile = {
          value               = "Enabled"
          complianceStandards = ["HIPAA"]
        }
      }
    }
  }
}

resource "azapi_resource" "models" {
  type      = "Microsoft.CognitiveServices/accounts@2025-06-01"
  name      = "models"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "AIServices"
    sku = {
      name = "S0"
    }
    properties = {
      customSubDomainName = "example-models"
    }
  }
}

resource "azapi_resource" "chat" {
  type      = "Microsoft.CognitiveServices/accounts/deployments@2025-06-01"
  name      = "chat"
  parent_id = azapi_resource.models.id
  body = {
    sku = {
      name     = "GlobalStandard"
      capacity = 50
    }
    properties = {
      model = {
        format  = "OpenAI"
        name    = "gpt-4o"
        version = "2024-11-20"
      }
    }
  }
}

resource "azapi_resource" "reserved" {
  type      = "Microsoft.CognitiveServices/accounts/deployments@2025-06-01"
  name      = "reserved"
  parent_id = azapi_resource.models.id
  body = {
    sku = {
      name     = "GlobalProvisionedManaged"
      capacity = 100
    }
    properties = {
      model = {
        format  = "OpenAI"
        name    = "gpt-4o"
        version = "2024-11-20"
      }
    }
  }
}

resource "azapi_resource" "learning" {
  type      = "Microsoft.MachineLearningServices/workspaces@2024-10-01"
  name      = "learning"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "Default"
    sku = {
      name = "Basic"
      tier = "Basic"
    }
    properties = {
      friendlyName = "example"
    }
  }
}

resource "azapi_resource" "trainers" {
  type      = "Microsoft.MachineLearningServices/workspaces/computes@2024-10-01"
  name      = "trainers"
  parent_id = azapi_resource.learning.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      computeType = "AmlCompute"
      properties = {
        vmSize     = "Standard_D2s_v5"
        vmPriority = "Dedicated"
        scaleSettings = {
          minNodeCount = 1
          maxNodeCount = 4
        }
      }
    }
  }
}

resource "azapi_resource" "cluster" {
  type      = "Microsoft.MachineLearningServices/workspaces/computes@2024-10-01"
  name      = "cluster"
  parent_id = azapi_resource.learning.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      computeType = "Kubernetes"
      resourceId  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.ContainerService/managedClusters/other"
    }
  }
}

resource "azapi_resource" "front" {
  type      = "Microsoft.Cdn/profiles@2024-09-01"
  name      = "front"
  parent_id = azapi_resource.main.id
  location  = "global"
  body = {
    sku = {
      name = "Standard_AzureFrontDoor"
    }
    properties = {}
  }
}

resource "azapi_resource" "front_end" {
  type      = "Microsoft.Cdn/profiles/afdEndpoints@2024-09-01"
  name      = "front_end"
  parent_id = azapi_resource.front.id
  location  = "global"
  body = {
    properties = {
      enabledState = "Enabled"
    }
  }
}

resource "azapi_resource" "older_cdn" {
  type      = "Microsoft.Cdn/profiles@2024-09-01"
  name      = "older_cdn"
  parent_id = azapi_resource.main.id
  location  = "global"
  body = {
    sku = {
      name = "Standard_Microsoft"
    }
  }
}

resource "azapi_resource" "kept" {
  type      = "Microsoft.RecoveryServices/vaults@2024-04-01"
  name      = "kept"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "RS0"
      tier = "Standard"
    }
    properties = {
      publicNetworkAccess = "Enabled"
    }
  }
}

resource "azapi_resource" "kept_vm" {
  type      = "Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers/protectedItems@2024-10-01"
  name      = "kept_vm"
  parent_id = "${azapi_resource.kept.id}/backupFabrics/Azure/protectionContainers/iaasvmcontainer;iaasvmcontainerv2;example;app"
  body = {
    properties = {
      protectedItemType = "Microsoft.Compute/virtualMachines"
      sourceResourceId  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/app"
    }
  }
}

resource "azapi_resource" "kept_shares" {
  type      = "Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers@2024-10-01"
  name      = "kept_shares"
  parent_id = "${azapi_resource.kept.id}/backupFabrics/Azure"
  body = {
    properties = {
      backupManagementType = "AzureStorage"
      containerType        = "StorageContainer"
      sourceResourceId     = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/example"
    }
  }
}

resource "azapi_resource" "kept_database" {
  type      = "Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers/protectedItems@2024-10-01"
  name      = "kept_database"
  parent_id = "${azapi_resource.kept.id}/backupFabrics/Azure/protectionContainers/vmappcontainer;compute;example;database"
  body = {
    properties = {
      protectedItemType = "AzureVmWorkloadSQLDatabase"
    }
  }
}
