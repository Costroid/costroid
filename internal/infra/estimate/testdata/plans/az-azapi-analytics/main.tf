terraform {
  required_providers {
    azapi = { source = "Azure/azapi", version = "2.14.0" }
  }
}

provider "azapi" {
  subscription_id = "00000000-0000-0000-0000-000000000000"
  tenant_id       = "00000000-0000-0000-0000-000000000000"
}

resource "azapi_resource" "main" {
  type     = "Microsoft.Resources/resourceGroups@2024-03-01"
  name     = "example"
  location = "westeurope"
}

resource "azapi_resource" "spark" {
  type      = "Microsoft.HDInsight/clusters@2021-06-01"
  name      = "example-spark"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      clusterVersion = "5.1"
      osType         = "Linux"
      clusterDefinition = {
        kind = "spark"
      }
      computeProfile = {
        roles = [
          {
            name                = "headnode"
            targetInstanceCount = 2
            hardwareProfile = {
              vmSize = "Standard_D12_V2"
            }
          },
          {
            name                = "workernode"
            targetInstanceCount = 4
            hardwareProfile = {
              vmSize = "Standard_D12_V2"
            }
            autoscale = {
              capacity = {
                minInstanceCount = 2
                maxInstanceCount = 6
              }
            }
          },
          {
            name                = "zookeepernode"
            targetInstanceCount = 3
            hardwareProfile = {
              vmSize = "Standard_A2_V2"
            }
          },
        ]
      }
      tier = "premium"
    }
  }
}

# A kind of cluster that azurerm does not make.
resource "azapi_resource" "custom" {
  type      = "Microsoft.HDInsight/clusters@2021-06-01"
  name      = "example-custom"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      clusterVersion = "5.1"
      osType         = "Linux"
      clusterDefinition = {
        kind = "Sandbox"
      }
      computeProfile = {
        roles = [
          {
            name                = "headnode"
            targetInstanceCount = 2
            hardwareProfile = {
              vmSize = "Standard_D12_V2"
            }
          },
          {
            name                = "workernode"
            targetInstanceCount = 4
            hardwareProfile = {
              vmSize = "Standard_D12_V2"
            }
            autoscale = {
              capacity = {
                minInstanceCount = 2
                maxInstanceCount = 6
              }
            }
          },
          {
            name                = "zookeepernode"
            targetInstanceCount = 3
            hardwareProfile = {
              vmSize = "Standard_A2_V2"
            }
          },
        ]
      }
    }
  }
}

# An autoscale that is off sets no number of instances.
resource "azapi_resource" "fixed" {
  type      = "Microsoft.Kusto/clusters@2024-04-13"
  name      = "example-fixed"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_E8ads_v5"
      tier     = "Standard"
      capacity = 3
    }
    properties = {
      optimizedAutoscale = {
        version   = 1
        isEnabled = false
        minimum   = 2
        maximum   = 6
      }
    }
  }
}

resource "azapi_resource" "scaled" {
  type      = "Microsoft.Kusto/clusters@2024-04-13"
  name      = "example-scaled"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard_E8ads_v5"
      tier     = "Standard"
      capacity = 3
    }
    properties = {
      optimizedAutoscale = {
        version   = 1
        isEnabled = true
        minimum   = 2
        maximum   = 6
      }
    }
  }
}

# Two of its three instances answer queries, which azurerm cannot state.
resource "azapi_resource" "models" {
  type      = "Microsoft.AnalysisServices/servers@2017-08-01"
  name      = "examplemodels"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "S1"
      capacity = 3
    }
    properties = {
    }
  }
}

resource "azapi_resource" "domain" {
  type      = "Microsoft.AAD/domainServices@2022-12-01"
  name      = "example.com"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      domainName = "example.com"
      sku        = "enterprise"
      replicaSets = [
        {
          location = "West Europe"
        },
        {
          location = "North Europe"
        },
      ]
    }
  }
}

resource "azapi_resource" "charts" {
  type      = "Microsoft.Dashboard/grafana@2025-08-01"
  name      = "example-charts"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard"
    }
    properties = {
    }
  }
}

resource "azapi_resource" "essential" {
  type      = "Microsoft.Dashboard/grafana@2023-09-01"
  name      = "example-essential"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Essential"
    }
    properties = {
    }
  }
}

# It lists no region, so it does not say how many copies Azure keeps.
resource "azapi_resource" "image" {
  type      = "Microsoft.Compute/galleries/images/versions@2024-03-03"
  name      = "1.0.0"
  parent_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Compute/galleries/shared/images/base"
  location  = azapi_resource.main.location
  body = {
    properties = {
      storageProfile = {
        source = {
          virtualMachineId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Compute/virtualMachines/golden"
        }
      }
    }
  }
}

resource "azapi_resource" "copy" {
  type      = "Microsoft.Compute/snapshots@2024-03-02"
  name      = "example-copy"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard_ZRS"
    }
    properties = {
      creationData = {
        createOption     = "Copy"
        sourceResourceId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Compute/disks/data"
      }
    }
  }
}

resource "azapi_resource" "logs" {
  type      = "Microsoft.Insights/scheduledQueryRules@2023-12-01"
  name      = "example-logs"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "LogToMetric"
    properties = {
      scopes = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.OperationalInsights/workspaces/logs"]
      criteria = {
        allOf = [
          {
            metricName = "errors"
          },
        ]
      }
    }
  }
}

resource "azapi_resource" "machine" {
  type      = "Microsoft.RecoveryServices/vaults/replicationFabrics/replicationProtectionContainers/replicationProtectedItems@2024-10-01"
  name      = "machine"
  parent_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.RecoveryServices/vaults/backup/replicationFabrics/site/replicationProtectionContainers/hosts"
  body = {
    properties = {
      providerSpecificDetails = {
        instanceType = "HyperVReplicaAzure"
      }
    }
  }
}

resource "azapi_resource" "share" {
  type      = "Microsoft.DataProtection/backupVaults/backupInstances@2025-07-01"
  name      = "share"
  parent_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.DataProtection/backupVaults/backup"
  body = {
    properties = {
      objectType = "BackupInstance"
      dataSourceInfo = {
        datasourceType = "Microsoft.DBforMySQL/flexibleServers"
        resourceID     = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.DBforMySQL/flexibleServers/orders"
      }
      policyInfo = {
        policyId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.DataProtection/backupVaults/backup/backupPolicies/weekly"
      }
    }
  }
}

# The tier is Standard unless the body states another.
resource "azapi_resource" "kafka" {
  type      = "Microsoft.HDInsight/clusters@2021-06-01"
  name      = "example-kafka"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      clusterVersion = "5.1"
      osType         = "Linux"
      clusterDefinition = {
        kind = "kafka"
      }
      computeProfile = {
        roles = [
          {
            name                = "headnode"
            targetInstanceCount = 2
            hardwareProfile = {
              vmSize = "Standard_D12_V2"
            }
          },
          {
            name                = "workernode"
            targetInstanceCount = 3
            hardwareProfile = {
              vmSize = "Standard_D12_V2"
            }
            dataDisksGroups = [
              {
                disksPerNode = 2
              },
            ]
          },
          {
            name                = "zookeepernode"
            targetInstanceCount = 3
            hardwareProfile = {
              vmSize = "Standard_A2_V2"
            }
          },
          {
            name                = "kafkamanagementnode"
            targetInstanceCount = 2
            hardwareProfile = {
              vmSize = "Standard_D12_V2"
            }
          },
        ]
      }
      kafkaRestProperties = {
        clientGroupInfo = {
          groupName = "operators"
          groupId   = "00000000-0000-0000-0000-000000000000"
        }
      }
    }
  }
}

resource "azapi_resource" "intranet" {
  type      = "Microsoft.AAD/domainServices@2022-12-01"
  name      = "intranet.example.com"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      domainName = "intranet.example.com"
      sku        = "Standard"
      replicaSets = [
        {
          location = "West Europe"
        },
      ]
    }
  }
}

resource "azapi_resource" "batch" {
  type      = "Microsoft.Batch/batchAccounts@2024-07-01"
  name      = "examplebatch"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
    }
  }
}

resource "azapi_resource" "grows" {
  type      = "Microsoft.Batch/batchAccounts/pools@2024-07-01"
  name      = "grows"
  parent_id = azapi_resource.batch.id
  body = {
    properties = {
      vmSize = "Standard_D2s_v5"
      scaleSettings = {
        autoScale = {
          formula = "$TargetDedicatedNodes = 3;"
        }
      }
      deploymentConfiguration = {
        virtualMachineConfiguration = {
          nodeAgentSkuId = "batch.node.ubuntu 24.04"
          imageReference = {
            publisher = "Canonical"
            offer     = "ubuntu-24_04-lts"
            sku       = "server"
            version   = "latest"
          }
        }
      }
    }
  }
}

# Of the nodes it does not state, the pool has none.
resource "azapi_resource" "spare" {
  type      = "Microsoft.Batch/batchAccounts/pools@2024-07-01"
  name      = "spare"
  parent_id = azapi_resource.batch.id
  body = {
    properties = {
      vmSize = "Standard_D2s_v5"
      scaleSettings = {
        fixedScale = {
          targetLowPriorityNodes = 4
        }
      }
      deploymentConfiguration = {
        virtualMachineConfiguration = {
          nodeAgentSkuId = "batch.node.ubuntu 24.04"
          imageReference = {
            publisher = "Canonical"
            offer     = "ubuntu-24_04-lts"
            sku       = "server"
            version   = "latest"
          }
        }
      }
    }
  }
}

resource "azapi_resource" "dedicated" {
  type      = "Microsoft.Batch/batchAccounts/pools@2024-07-01"
  name      = "dedicated"
  parent_id = azapi_resource.batch.id
  body = {
    properties = {
      vmSize = "Standard_D2s_v5"
      scaleSettings = {
        fixedScale = {
          targetDedicatedNodes = 1
        }
      }
      deploymentConfiguration = {
        virtualMachineConfiguration = {
          nodeAgentSkuId = "batch.node.ubuntu 24.04"
          imageReference = {
            publisher = "Canonical"
            offer     = "ubuntu-24_04-lts"
            sku       = "server"
            version   = "latest"
          }
        }
      }
    }
  }
}

resource "azapi_resource" "errors" {
  type      = "Microsoft.Insights/scheduledQueryRules@2023-12-01"
  name      = "example-errors"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "LogAlert"
    properties = {
      enabled             = true
      scopes              = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.OperationalInsights/workspaces/logs"]
      targetResourceTypes = ["Microsoft.Compute/virtualMachines"]
      evaluationFrequency = "PT5M"
      criteria = {
        allOf = [
          {
            query           = "Heartbeat"
            timeAggregation = "Count"
            operator        = "GreaterThan"
            threshold       = 5
          },
        ]
      }
    }
  }
}

resource "azapi_resource" "vault" {
  type      = "Microsoft.KeyVault/vaults@2024-11-01"
  name      = "example-vault"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      tenantId = "00000000-0000-0000-0000-000000000000"
      sku = {
        family = "A"
        name   = "premium"
      }
    }
  }
}

# A key of 2,048 bits, unless the body states another size.
resource "azapi_resource" "signing" {
  type      = "Microsoft.KeyVault/vaults/keys@2024-11-01"
  name      = "signing"
  parent_id = azapi_resource.vault.id
  body = {
    properties = {
      kty = "RSA-HSM"
    }
  }
}

resource "azapi_resource" "lustre" {
  type      = "Microsoft.StorageCache/amlFilesystems@2024-07-01"
  name      = "example-lustre"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "AMLFS-Durable-Premium-125"
    }
    properties = {
      storageCapacityTiB = 48
      filesystemSubnet   = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/virtualNetworks/shop/subnets/files"
      maintenanceWindow = {
        dayOfWeek    = "Sunday"
        timeOfDayUTC = "02:00"
      }
      hsm = {
        settings = {
          container        = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Storage/storageAccounts/archive/blobServices/default/containers/cold"
          loggingContainer = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Storage/storageAccounts/archive/blobServices/default/containers/logs"
        }
      }
    }
  }
}

# Later versions of the API have the SKU beside the properties.
resource "azapi_resource" "stream" {
  type      = "Microsoft.StreamAnalytics/streamingjobs@2021-10-01-preview"
  name      = "example-stream"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "StandardV2"
    }
    properties = {
      jobType = "Cloud"
      transformation = {
        name = "main"
        properties = {
          streamingUnits = 12
          query          = "SELECT * INTO out FROM events"
        }
      }
    }
  }
}

resource "azapi_resource" "hadoop" {
  type      = "Microsoft.HDInsight/clusters@2021-06-01"
  name      = "example-hadoop"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      clusterVersion = "5.1"
      osType         = "Linux"
      clusterDefinition = {
        kind = "Hadoop"
      }
      computeProfile = {
        roles = [
          {
            name                = "headnode"
            targetInstanceCount = 2
            hardwareProfile = {
              vmSize = "Standard_D12_V2"
            }
          },
          {
            name                = "workernode"
            targetInstanceCount = 2
            hardwareProfile = {
              vmSize = "Standard_D12_V2"
            }
          },
          {
            name                = "zookeepernode"
            targetInstanceCount = 3
            hardwareProfile = {
              vmSize = "Standard_A2_V2"
            }
          },
          {
            name                = "edgenode"
            targetInstanceCount = 1
            hardwareProfile = {
              vmSize = "Standard_D12_V2"
            }
          },
        ]
      }
    }
  }
}

resource "azapi_resource" "recovery" {
  type      = "Microsoft.RecoveryServices/vaults@2024-10-01"
  name      = "example-recovery"
  parent_id = azapi_resource.main.id
  location  = "northeurope"
  body = {
    sku = {
      name = "RS0"
      tier = "Standard"
    }
    properties = {
    }
  }
}

resource "azapi_resource" "fabric" {
  type      = "Microsoft.RecoveryServices/vaults/replicationFabrics@2024-10-01"
  name      = "west"
  parent_id = azapi_resource.recovery.id
  body = {
    properties = {
      customDetails = {
        instanceType = "Azure"
        location     = "westeurope"
      }
    }
  }
}

resource "azapi_resource" "hosts" {
  type      = "Microsoft.RecoveryServices/vaults/replicationFabrics/replicationProtectionContainers@2024-10-01"
  name      = "hosts"
  parent_id = azapi_resource.fabric.id
  body = {
    properties = {
      providerSpecificInput = [
        {
          instanceType = "A2A"
        },
      ]
    }
  }
}

# Its vault, three levels up, is in the region that sets the price.
resource "azapi_resource" "protected" {
  type      = "Microsoft.RecoveryServices/vaults/replicationFabrics/replicationProtectionContainers/replicationProtectedItems@2024-10-01"
  name      = "protected"
  parent_id = azapi_resource.hosts.id
  body = {
    properties = {
      providerSpecificDetails = {
        instanceType   = "A2A"
        fabricObjectId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Compute/virtualMachines/orders"
      }
    }
  }
}
