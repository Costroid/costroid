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

# Azure reads its words in any case, so the estimate does too.
resource "azapi_resource" "scaled" {
  type      = "Microsoft.ContainerService/managedClusters@2025-05-01"
  name      = "example-scaled"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Base"
      tier = "standard"
    }
    properties = {
      nodeProvisioningProfile = {
        mode = "manual"
      }
      agentPoolProfiles = [
        {
          name               = "system"
          mode               = "System"
          vmSize             = "Standard_D4s_v5"
          osDiskType         = "managed"
          enableAutoScaling  = true
          minCount           = 2
          maxCount           = 5
          enableNodePublicIP = true
        },
      ]
      networkProfile = {
        loadBalancerSku = "Standard"
        outboundType    = "loadbalancer"
        loadBalancerProfile = {
          outboundIPs = {
            publicIPs = [
              {
                id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/publicIPAddresses/egress"
              },
            ]
          }
        }
      }
    }
  }
}

resource "azapi_resource" "hosted" {
  type      = "Microsoft.ContainerService/managedClusters@2025-05-01"
  name      = "example-hosted"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      agentPoolProfiles = [
        {
          name                 = "system"
          mode                 = "System"
          count                = 1
          vmSize               = "Standard_D2s_v5"
          enableNodePublicIP   = true
          nodePublicIPPrefixID = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/publicIPPrefixes/nodes"
          hostGroupID          = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Compute/hostGroups/nodes"
        },
      ]
      networkProfile = {
        loadBalancerSku = "Basic"
        loadBalancerProfile = {
          outboundIPPrefixes = {
            publicIPPrefixes = [
              {
                id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/publicIPPrefixes/egress"
              },
            ]
          }
        }
      }
    }
  }
}

# A pool that states no count has one node.
resource "azapi_resource" "one" {
  type      = "Microsoft.ContainerService/managedClusters/agentPools@2025-05-01"
  name      = "one"
  parent_id = azapi_resource.scaled.id
  body = {
    properties = {
      vmSize               = "Standard_D2s_v5"
      osDiskType           = "managed"
      osDiskSizeGB         = 200
      osType               = "windows"
      scaleSetPriority     = "regular"
      enableNodePublicIP   = true
      nodePublicIPPrefixID = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/publicIPPrefixes/nodes"
    }
  }
}

resource "azapi_resource" "unset_size" {
  type      = "Microsoft.ContainerService/managedClusters/agentPools@2025-05-01"
  name      = "unset"
  parent_id = azapi_resource.scaled.id
  body = {
    properties = {
      vmSize             = "Standard_D2s_v5"
      enableAutoScaling  = true
      minCount           = 2
      maxCount           = 3
      scaleSetPriority   = "spot"
      enableNodePublicIP = true
      osDiskType         = "Managed"
      osDiskSizeGB       = 0
    }
  }
}

resource "azapi_resource" "on_host" {
  type      = "Microsoft.ContainerService/managedClusters/agentPools@2025-05-01"
  name      = "onhost"
  parent_id = azapi_resource.hosted.id
  body = {
    properties = {
      vmSize      = "Standard_D2s_v5"
      count       = 2
      osDiskType  = "Ephemeral"
      hostGroupID = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Compute/hostGroups/nodes"
    }
  }
}

resource "azapi_resource" "old_gateway" {
  type      = "Microsoft.Network/applicationGateways@2024-05-01"
  name      = "example-gateway"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = {
        tier     = "standard_V2"
        capacity = 2
      }
    }
  }
}

resource "azapi_resource" "inspect" {
  type      = "Microsoft.Network/loadBalancers@2024-05-01"
  name      = "example-inspect"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "gateway"
    }
    properties = {
      frontendIPConfigurations = [
        {
          name = "inside"
          properties = {
            subnet = {
              id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/virtualNetworks/a/subnets/b"
            }
          }
        },
      ]
      loadBalancingRules = [
        {
          name = "all"
          properties = {
            protocol     = "All"
            frontendPort = 0
          }
        },
      ]
    }
  }
}

resource "azapi_resource" "chained" {
  type      = "Microsoft.Network/loadBalancers@2024-05-01"
  name      = "example-chained"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "standard"
      tier = "regional"
    }
    properties = {
      frontendIPConfigurations = [
        {
          name = "outside"
          properties = {
            publicIPAddress = {
              id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/publicIPAddresses/web"
            }
            gatewayLoadBalancer = {
              id = azapi_resource.inspect.id
            }
          }
        },
      ]
    }
  }
}

resource "azapi_resource" "across" {
  type      = "Microsoft.Network/loadBalancers@2024-05-01"
  name      = "example-across"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard"
      tier = "global"
    }
    properties = {
      loadBalancingRules = [
        {
          name = "web"
          properties = {
            protocol     = "Tcp"
            frontendPort = 443
          }
        },
      ]
    }
  }
}

resource "azapi_resource" "world" {
  type      = "Microsoft.DocumentDB/databaseAccounts@2025-04-15"
  name      = "example-world"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "GlobalDocumentDB"
    properties = {
      databaseAccountOfferType = "Standard"
      locations = [
        {
          locationName     = "West Europe"
          failoverPriority = 0
        },
      ]
      enableMultipleWriteLocations = true
      enableAnalyticalStorage      = true
      enableFreeTier               = true
      backupPolicy = {
        type = "periodic"
        periodicModeProperties = {
          backupIntervalInMinutes        = 240
          backupRetentionIntervalInHours = 24
        }
      }
    }
  }
}

resource "azapi_resource" "orders" {
  type      = "Microsoft.DocumentDB/databaseAccounts/sqlDatabases@2025-04-15"
  name      = "orders"
  parent_id = azapi_resource.world.id
  body = {
    properties = {
      resource = {
        id = "orders"
      }
      options = {
        autoscaleSettings = {
          maxThroughput = 2000
        }
      }
    }
  }
}

resource "azapi_resource" "lines" {
  type      = "Microsoft.DocumentDB/databaseAccounts/sqlDatabases/containers@2025-04-15"
  name      = "lines"
  parent_id = azapi_resource.orders.id
  body = {
    properties = {
      resource = {
        id = "lines"
      }
      options = {
        throughput = 500
      }
    }
  }
}

resource "azapi_resource" "lists" {
  type      = "Microsoft.DocumentDB/databaseAccounts@2025-04-15"
  name      = "example-lists"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "MongoDB"
    properties = {
      databaseAccountOfferType = "Standard"
      locations = [
        {
          locationName     = "West Europe"
          failoverPriority = 0
        },
      ]
      capabilities = [
        {
          name = "EnableMongo"
        },
      ]
      backupPolicy = {
        type = "Continuous"
        continuousModeProperties = {
          tier = "continuous7days"
        }
      }
    }
  }
}

resource "azapi_resource" "todo" {
  type      = "Microsoft.DocumentDB/databaseAccounts/mongodbDatabases@2025-04-15"
  name      = "todo"
  parent_id = azapi_resource.lists.id
  body = {
    properties = {
      resource = {
        id = "todo"
      }
      options = {
        throughput = 400
      }
    }
  }
}

resource "azapi_resource" "items" {
  type      = "Microsoft.DocumentDB/databaseAccounts/mongodbDatabases/collections@2025-04-15"
  name      = "items"
  parent_id = azapi_resource.todo.id
  body = {
    properties = {
      resource = {
        id = "items"
      }
      options = {
        autoscaleSettings = {
          maxThroughput = 3000
        }
      }
    }
  }
}

resource "azapi_resource" "seen" {
  type      = "Microsoft.DocumentDB/databaseAccounts/mongodbDatabases/collections@2025-04-15"
  name      = "seen"
  parent_id = azapi_resource.todo.id
  body = {
    properties = {
      resource = {
        id = "seen"
      }
      options = {
        throughput = 700
      }
    }
  }
}

resource "azapi_resource" "shared" {
  type      = "Microsoft.DocumentDB/databaseAccounts/mongodbDatabases@2025-04-15"
  name      = "shared"
  parent_id = azapi_resource.lists.id
  body = {
    properties = {
      resource = {
        id = "shared"
      }
      options = {
        autoscaleSettings = {
          maxThroughput = 1000
        }
      }
    }
  }
}

resource "azapi_resource" "people" {
  type      = "Microsoft.DocumentDB/databaseAccounts@2025-04-15"
  name      = "example-people"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "GlobalDocumentDB"
    properties = {
      databaseAccountOfferType = "Standard"
      locations = [
        {
          locationName     = "West Europe"
          failoverPriority = 0
        },
      ]
      capabilities = [
        {
          name = "EnableGremlin"
        },
      ]
      backupPolicy = {
        type = "Periodic"
        periodicModeProperties = {
          backupIntervalInMinutes        = 1440
          backupRetentionIntervalInHours = 48
        }
      }
    }
  }
}

resource "azapi_resource" "friends" {
  type      = "Microsoft.DocumentDB/databaseAccounts/gremlinDatabases@2025-04-15"
  name      = "friends"
  parent_id = azapi_resource.people.id
  body = {
    properties = {
      resource = {
        id = "friends"
      }
      options = {
        throughput = 600
      }
    }
  }
}

resource "azapi_resource" "families" {
  type      = "Microsoft.DocumentDB/databaseAccounts/gremlinDatabases@2025-04-15"
  name      = "families"
  parent_id = azapi_resource.people.id
  body = {
    properties = {
      resource = {
        id = "families"
      }
      options = {
        autoscaleSettings = {
          maxThroughput = 1000
        }
      }
    }
  }
}

resource "azapi_resource" "follows" {
  type      = "Microsoft.DocumentDB/databaseAccounts/gremlinDatabases/graphs@2025-04-15"
  name      = "follows"
  parent_id = azapi_resource.friends.id
  body = {
    properties = {
      resource = {
        id = "follows"
      }
      options = {
        autoscaleSettings = {
          maxThroughput = 5000
        }
      }
    }
  }
}

resource "azapi_resource" "blocks" {
  type      = "Microsoft.DocumentDB/databaseAccounts/gremlinDatabases/graphs@2025-04-15"
  name      = "blocks"
  parent_id = azapi_resource.friends.id
  body = {
    properties = {
      resource = {
        id = "blocks"
      }
      options = {
        throughput = 800
      }
    }
  }
}

resource "azapi_resource" "metrics" {
  type      = "Microsoft.DocumentDB/databaseAccounts@2025-04-15"
  name      = "example-metrics"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "GlobalDocumentDB"
    properties = {
      databaseAccountOfferType = "Standard"
      locations = [
        {
          locationName     = "West Europe"
          failoverPriority = 0
        },
      ]
      capabilities = [
        {
          name = "EnableCassandra"
        },
      ]
    }
  }
}

resource "azapi_resource" "hourly" {
  type      = "Microsoft.DocumentDB/databaseAccounts/cassandraKeyspaces@2025-04-15"
  name      = "hourly"
  parent_id = azapi_resource.metrics.id
  body = {
    properties = {
      resource = {
        id = "hourly"
      }
      options = {
        throughput = 900
      }
    }
  }
}

resource "azapi_resource" "daily" {
  type      = "Microsoft.DocumentDB/databaseAccounts/cassandraKeyspaces@2025-04-15"
  name      = "daily"
  parent_id = azapi_resource.metrics.id
  body = {
    properties = {
      resource = {
        id = "daily"
      }
      options = {
        autoscaleSettings = {
          maxThroughput = 6000
        }
      }
    }
  }
}

resource "azapi_resource" "settings" {
  type      = "Microsoft.DocumentDB/databaseAccounts@2025-04-15"
  name      = "example-settings"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "GlobalDocumentDB"
    properties = {
      databaseAccountOfferType = "Standard"
      locations = [
        {
          locationName     = "West Europe"
          failoverPriority = 0
        },
      ]
      capabilities = [
        {
          name = "EnableTable"
        },
      ]
    }
  }
}

resource "azapi_resource" "users" {
  type      = "Microsoft.DocumentDB/databaseAccounts/tables@2025-04-15"
  name      = "users"
  parent_id = azapi_resource.settings.id
  body = {
    properties = {
      resource = {
        id = "users"
      }
      options = {
        throughput = 1000
      }
    }
  }
}

resource "azapi_resource" "flags" {
  type      = "Microsoft.DocumentDB/databaseAccounts/tables@2025-04-15"
  name      = "flags"
  parent_id = azapi_resource.settings.id
  body = {
    properties = {
      resource = {
        id = "flags"
      }
      options = {
        autoscaleSettings = {
          maxThroughput = 7000
        }
      }
    }
  }
}

resource "azapi_resource" "sql" {
  type      = "Microsoft.Sql/servers@2023-08-01"
  name      = "example-sql"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      version = "12.0"
    }
  }
}

resource "azapi_resource" "serverless" {
  type      = "Microsoft.Sql/servers/databases@2023-08-01"
  name      = "serverless"
  parent_id = azapi_resource.sql.id
  body = {
    sku = {
      name = "GP_S_Gen5_2"
    }
    properties = {
      minCapacity                      = 0.5
      autoPauseDelay                   = -1
      licenseType                      = "licenseincluded"
      requestedBackupStorageRedundancy = "local"
    }
  }
}

resource "azapi_resource" "large" {
  type      = "Microsoft.Sql/servers/databases@2023-08-01"
  name      = "large"
  parent_id = azapi_resource.sql.id
  body = {
    sku = {
      name = "HS_Gen5_2"
    }
    properties = {
      highAvailabilityReplicaCount = 1
    }
  }
}

resource "azapi_resource" "owned" {
  type      = "Microsoft.Sql/servers/databases@2023-08-01"
  name      = "owned"
  parent_id = azapi_resource.sql.id
  body = {
    sku = {
      name = "GP_Gen5_2"
    }
    properties = {
      maxSizeBytes = 34359738368
      licenseType  = "baseprice"
    }
  }
}

resource "azapi_resource" "trial" {
  type      = "Microsoft.Sql/servers/databases@2023-08-01"
  name      = "trial"
  parent_id = azapi_resource.sql.id
  body = {
    sku = {
      name = "GP_S_Gen5_2"
    }
    properties = {
      useFreeLimit = true
    }
  }
}

resource "azapi_resource" "named" {
  type      = "Microsoft.Sql/servers/databases@2023-08-01"
  name      = "named"
  parent_id = azapi_resource.sql.id
  body = {
    sku = {
      name = "HS_Gen5_2"
    }
    properties = {
      secondaryType = "Named"
    }
  }
}

resource "azapi_resource" "zones" {
  type      = "Microsoft.Sql/servers/elasticPools@2023-08-01"
  name      = "zones"
  parent_id = azapi_resource.sql.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "GP_Gen5"
      capacity = 4
    }
    properties = {
      maxSizeBytes  = 107374182400
      zoneRedundant = true
      licenseType   = "baseprice"
    }
  }
}

resource "azapi_resource" "grown" {
  type      = "Microsoft.Sql/servers/elasticPools@2023-08-01"
  name      = "grown"
  parent_id = azapi_resource.sql.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "HS_Gen5"
      capacity = 4
    }
    properties = {
      highAvailabilityReplicaCount = 2
    }
  }
}

resource "azapi_resource" "instance" {
  type      = "Microsoft.Sql/managedInstances@2024-08-01-preview"
  name      = "example-instance"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "GP_Gen5"
    }
    properties = {
      vCores               = 4
      storageSizeInGB      = 64
      licenseType          = "licenseincluded"
      hybridSecondaryUsage = "active"
      isGeneralPurposeV2   = true
      storageIOps          = 500
    }
  }
}

resource "azapi_resource" "nights" {
  type      = "Microsoft.Sql/managedInstances/startStopSchedules@2023-08-01"
  name      = "default"
  parent_id = azapi_resource.instance.id
  body = {
    properties = {
      scheduleList = [
        {
          startDay  = "Monday"
          startTime = "07:00"
          stopDay   = "Friday"
          stopTime  = "19:00"
        },
      ]
    }
  }
}

resource "azapi_resource" "spread" {
  type      = "Microsoft.Sql/managedInstances@2024-08-01-preview"
  name      = "example-spread"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "GP_Gen5"
    }
    properties = {
      vCores                           = 4
      storageSizeInGB                  = 32
      zoneRedundant                    = true
      requestedBackupStorageRedundancy = "Zone"
    }
  }
}

resource "azapi_resource" "passive" {
  type      = "Microsoft.Sql/managedInstances@2024-08-01-preview"
  name      = "example-passive"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "GP_Gen5"
    }
    properties = {
      vCores               = 4
      storageSizeInGB      = 32
      hybridSecondaryUsage = "passive"
    }
  }
}

resource "azapi_resource" "in_pool" {
  type      = "Microsoft.Sql/managedInstances@2024-08-01-preview"
  name      = "example-in-pool"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "GP_Gen5"
    }
    properties = {
      vCores          = 2
      storageSizeInGB = 32
      instancePoolId  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Sql/instancePools/shared"
    }
  }
}

resource "azapi_resource" "free_offer" {
  type      = "Microsoft.Sql/managedInstances@2024-08-01-preview"
  name      = "example-free"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "GP_Gen5"
    }
    properties = {
      vCores          = 4
      storageSizeInGB = 64
      pricingModel    = "Freemium"
    }
  }
}

resource "azapi_resource" "sharded" {
  type      = "Microsoft.DBforPostgreSQL/flexibleServers@2025-08-01"
  name      = "example-sharded"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard_D2ds_v5"
      tier = "GeneralPurpose"
    }
    properties = {
      version = "17"
      cluster = {
        clusterSize = 2
      }
      storage = {
        storageSizeGB = 128
        type          = "premium_lrs"
        tier          = "P20"
      }
      backup = {
        geoRedundantBackup = "Enabled"
      }
      highAvailability = {
        mode = "disabled"
      }
    }
  }
}

resource "azapi_resource" "fast_disk" {
  type      = "Microsoft.DBforPostgreSQL/flexibleServers@2025-08-01"
  name      = "example-fast-disk"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard_D2ds_v5"
      tier = "GeneralPurpose"
    }
    properties = {
      version = "17"
      cluster = {
        clusterSize = 0
      }
      storage = {
        storageSizeGB = 64
        type          = "premiumv2_lrs"
      }
    }
  }
}

resource "azapi_resource" "mirrored" {
  type      = "Microsoft.DBforMySQL/flexibleServers@2023-12-30"
  name      = "example-mirrored"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard_D2ds_v4"
      tier = "GeneralPurpose"
    }
    properties = {
      version = "8.0.21"
      storage = {
        storageSizeGB = 100
        iops          = 800
        autoIoScaling = "Disabled"
      }
      backup = {
        geoRedundantBackup = "Enabled"
      }
      highAvailability = {
        mode = "zoneredundant"
      }
    }
  }
}

resource "azapi_resource" "first" {
  type      = "Microsoft.Cache/redis@2024-11-01"
  name      = "example-first"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    zones = ["1", "2"]
    properties = {
      sku = {
        name     = "premium"
        family   = "P"
        capacity = 1
      }
      replicasPerMaster = 3
    }
  }
}

resource "azapi_resource" "copy" {
  type      = "Microsoft.Cache/redis/linkedServers@2024-11-01"
  name      = "example-second"
  parent_id = azapi_resource.first.id
  body = {
    properties = {
      linkedRedisCacheId       = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Cache/redis/example-second"
      linkedRedisCacheLocation = "northeurope"
      serverRole               = "Secondary"
    }
  }
}

resource "azapi_resource" "enterprise" {
  type      = "Microsoft.Cache/redisEnterprise@2025-07-01"
  name      = "example-enterprise"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Enterprise_E10"
      capacity = 2
    }
  }
}

resource "azapi_resource" "environment" {
  type      = "Microsoft.Web/hostingEnvironments@2024-11-01"
  name      = "example-environment"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "ASEV3"
    properties = {
      virtualNetwork = {
        id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/virtualNetworks/a/subnets/b"
      }
    }
  }
}

resource "azapi_resource" "hosts" {
  type      = "Microsoft.Web/hostingEnvironments@2024-11-01"
  name      = "example-hosts"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "ASEV3"
    properties = {
      dedicatedHostCount = 2
      virtualNetwork = {
        id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/virtualNetworks/a/subnets/c"
      }
    }
  }
}

resource "azapi_resource" "domain" {
  type      = "Microsoft.Web/sites/hostNameBindings@2024-11-01"
  name      = "www.example.com"
  parent_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Web/sites/example"
  body = {
    properties = {
      sslState   = "ipbasedenabled"
      thumbprint = "0000000000000000000000000000000000000000"
    }
  }
}

resource "azapi_resource" "isolated" {
  type      = "Microsoft.Web/serverfarms@2024-11-01"
  name      = "example-isolated"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "i1v2"
      capacity = 1
    }
    properties = {
      hostingEnvironmentProfile = {
        id = azapi_resource.environment.id
      }
    }
  }
}

resource "azapi_resource" "bursts" {
  type      = "Microsoft.Web/serverfarms@2024-11-01"
  name      = "example-bursts"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "linux"
    sku = {
      name     = "P1v3"
      capacity = 2
    }
    properties = {
      reserved            = true
      elasticScaleEnabled = true
    }
  }
}

resource "azapi_resource" "boxes" {
  type      = "Microsoft.Web/serverfarms@2024-11-01"
  name      = "example-boxes"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "P1v3"
    }
    properties = {
      hyperV = true
    }
  }
}

resource "azapi_resource" "older_boxes" {
  type      = "Microsoft.Web/serverfarms@2024-11-01"
  name      = "example-older-boxes"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "P1v3"
    }
    properties = {
      isXenon = true
    }
  }
}

resource "azapi_resource" "evicted" {
  type      = "Microsoft.Web/serverfarms@2024-11-01"
  name      = "example-evicted"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "P1v3"
    }
    properties = {
      isSpot = true
    }
  }
}

resource "azapi_resource" "own_cluster" {
  type      = "Microsoft.Web/serverfarms@2024-11-01"
  name      = "example-own-cluster"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "P1v3"
    }
    properties = {
      kubeEnvironmentProfile = {
        id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Web/kubeEnvironments/own"
      }
    }
  }
}

resource "azapi_resource" "registry" {
  type      = "Microsoft.ContainerRegistry/registries@2023-07-01"
  name      = "exampleimages"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "basic"
    }
  }
}

resource "azapi_resource" "apps" {
  type      = "Microsoft.App/managedEnvironments@2025-01-01"
  name      = "example-apps"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      workloadProfiles = [
        {
          name                = "steady"
          workloadProfileType = "D4"
          minimumCount        = 1
        },
      ]
    }
  }
}

resource "azapi_resource" "versions" {
  type      = "Microsoft.App/containerApps@2025-01-01"
  name      = "example-versions"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      environmentId = azapi_resource.apps.id
      configuration = {
        activeRevisionsMode = "multiple"
      }
      template = {
        containers = [
          {
            name = "app"
            resources = {
              cpu    = 0.25
              memory = "0.5Gi"
            }
          },
        ]
        scale = {
          minReplicas = 1
        }
      }
    }
  }
}

resource "azapi_resource" "index" {
  type      = "Microsoft.App/jobs@2025-01-01"
  name      = "example-index"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      environmentId       = azapi_resource.apps.id
      workloadProfileName = "steady"
      template = {
        containers = [
          {
            name = "job"
            resources = {
              cpu    = 1
              memory = "2Gi"
            }
          },
        ]
      }
    }
  }
}
