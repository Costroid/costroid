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

# Azure reads its words in any case, so the estimate does too.
resource "azapi_resource" "bus" {
  type      = "Microsoft.ServiceBus/namespaces@2024-01-01"
  name      = "example-bus"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  schema_validation_enabled = false
  body = {
    sku = {
      name     = "premium"
      tier     = "Premium"
      capacity = 2
    }
  }
}

resource "azapi_resource" "orders" {
  type      = "Microsoft.ServiceBus/namespaces/queues@2024-01-01"
  name      = "orders"
  parent_id = azapi_resource.bus.id
  body = {
    properties = {
      maxSizeInMegabytes = 1024
    }
  }
}

resource "azapi_resource" "hubs" {
  type      = "Microsoft.EventHub/namespaces@2024-01-01"
  name      = "example-hubs"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard"
      tier     = "Standard"
      capacity = 3
    }
    properties = {
      isAutoInflateEnabled   = true
      maximumThroughputUnits = 10
    }
  }
}

resource "azapi_resource" "api" {
  type      = "Microsoft.ApiManagement/service@2024-05-01"
  name      = "example-api"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Premium"
      capacity = 2
    }
    properties = {
      publisherName  = "Example"
      publisherEmail = "api@example.com"
      additionalLocations = [
        {
          location = "North Europe"
          sku = {
            name     = "Premium"
            capacity = 1
          }
        },
      ]
    }
  }
}

# A SKU of gateway that azurerm does not make.
resource "azapi_resource" "gateway" {
  type      = "Microsoft.ApiManagement/gateways@2024-05-01"
  name      = "example-gateway"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "WorkspaceGatewayStandard"
      capacity = 1
    }
    properties = {
    }
  }
}

resource "azapi_resource" "worker" {
  type      = "Microsoft.ContainerInstance/containerGroups@2025-09-01"
  name      = "example-worker"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      osType        = "linux"
      restartPolicy = "Always"
      containers = [
        {
          name = "app"
          properties = {
            image = "mcr.microsoft.com/azuredocs/aci-helloworld:latest"
            resources = {
              requests = {
                cpu        = 1
                memoryInGB = 2
              }
            }
          }
        },
        {
          name = "sidecar"
          properties = {
            image = "mcr.microsoft.com/azuredocs/aci-helloworld:latest"
            resources = {
              requests = {
                cpu        = 0.5
                memoryInGB = 0.5
              }
            }
          }
        },
      ]
    }
  }
}

# It takes its containers from a profile, which holds their size.
resource "azapi_resource" "empty" {
  type      = "Microsoft.ContainerInstance/containerGroups@2025-09-01"
  name      = "example-empty"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      osType     = "Linux"
      containers = []
      containerGroupProfile = {
        id       = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.ContainerInstance/containerGroupProfiles/small"
        revision = 1
      }
    }
  }
}

resource "azapi_resource" "plan" {
  type      = "Microsoft.Web/serverfarms@2024-11-01"
  name      = "example-plan"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "functionapp"
    sku = {
      name = "FC1"
      tier = "FlexConsumption"
    }
    properties = {
      reserved = true
    }
  }
}

resource "azapi_resource" "flex" {
  type      = "Microsoft.Web/sites@2024-11-01"
  name      = "example-flex"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "functionapp,linux"
    properties = {
      serverFarmId = azapi_resource.plan.id
      functionAppConfig = {
        scaleAndConcurrency = {
          instanceMemoryMB     = 2048
          maximumInstanceCount = 40
          alwaysReady = [
            {
              name          = "http"
              instanceCount = 2
            },
          ]
        }
      }
    }
  }
}

# The plan it runs on is charged, and not the app.
resource "azapi_resource" "site" {
  type      = "Microsoft.Web/sites@2024-11-01"
  name      = "example-site"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "app,linux"
    properties = {
      serverFarmId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Web/serverfarms/shared"
    }
  }
}

# It runs in a Container Apps environment, not on a plan.
resource "azapi_resource" "hosted" {
  type      = "Microsoft.Web/sites@2024-11-01"
  name      = "example-hosted"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "functionapp,linux,container,azurecontainerapps"
    properties = {
      managedEnvironmentId = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.App/managedEnvironments/apps"
    }
  }
}

resource "azapi_resource" "factory" {
  type      = "Microsoft.DataFactory/factories@2018-06-01"
  name      = "example-factory"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
    }
  }
}

resource "azapi_resource" "flows" {
  type      = "Microsoft.DataFactory/factories/integrationRuntimes@2018-06-01"
  name      = "flows"
  parent_id = azapi_resource.factory.id
  body = {
    properties = {
      type = "Managed"
      typeProperties = {
        computeProperties = {
          location = "AutoResolve"
          dataFlowProperties = {
            computeType = "General"
            coreCount   = 8
            timeToLive  = 10
          }
        }
      }
    }
  }
}

# The properties of SSIS make it a runtime of its own kind.
resource "azapi_resource" "packages" {
  type      = "Microsoft.DataFactory/factories/integrationRuntimes@2018-06-01"
  name      = "packages"
  parent_id = azapi_resource.factory.id
  body = {
    properties = {
      type = "Managed"
      typeProperties = {
        computeProperties = {
          location      = "West Europe"
          nodeSize      = "Standard_D4_v3"
          numberOfNodes = 2
        }
        ssisProperties = {
          catalogInfo = {
            catalogServerEndpoint = "example.database.windows.net"
            catalogPricingTier    = "S1"
          }
        }
      }
    }
  }
}

resource "azapi_resource" "office" {
  type      = "Microsoft.DataFactory/factories/integrationRuntimes@2018-06-01"
  name      = "office"
  parent_id = azapi_resource.factory.id
  body = {
    properties = {
      type = "SelfHosted"
    }
  }
}

resource "azapi_resource" "files" {
  type      = "Microsoft.Storage/storageAccounts@2024-01-01"
  name      = "examplefiles"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "FileStorage"
    sku = {
      name = "Premium_LRS"
    }
    properties = {
    }
  }
}

resource "azapi_resource" "service" {
  type      = "Microsoft.Storage/storageAccounts/fileServices@2024-01-01"
  name      = "default"
  parent_id = azapi_resource.files.id
  body = {
    properties = {
    }
  }
}

# Its account is that of the file service it is a part of.
resource "azapi_resource" "work" {
  type      = "Microsoft.Storage/storageAccounts/fileServices/shares@2024-01-01"
  name      = "work"
  parent_id = azapi_resource.service.id
  body = {
    properties = {
      shareQuota       = 200
      enabledProtocols = "SMB"
    }
  }
}

resource "azapi_resource" "search" {
  type      = "Microsoft.Search/searchServices@2023-11-01"
  name      = "example-search"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  schema_validation_enabled = false
  body = {
    sku = {
      name = "Standard"
    }
    properties = {
      replicaCount   = 3
      partitionCount = 1
      semanticSearch = "disabled"
    }
  }
}

resource "azapi_resource" "insights" {
  type      = "Microsoft.Insights/components@2020-02-02"
  name      = "example-insights"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "web"
    properties = {
      Application_Type = "web"
    }
  }
}

# The body does not say whether the test is on.
resource "azapi_resource" "home" {
  type      = "Microsoft.Insights/webtests@2022-06-15"
  name      = "example-home"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "standard"
    properties = {
      Name               = "home"
      SyntheticMonitorId = "home"
      Kind               = "standard"
      Frequency          = 300
      Locations = [
        {
          Id = "emea-nl-ams-azr"
        },
        {
          Id = "emea-gb-db3-azr"
        },
      ]
      Request = {
        RequestUrl = "https://example.com"
      }
    }
  }
}

# A Premium_P2 service starts with 100 units.
resource "azapi_resource" "signals" {
  type      = "Microsoft.SignalRService/signalR@2024-03-01"
  name      = "example-signals"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Premium_P2"
    }
    properties = {
    }
  }
}

resource "azapi_resource" "dedicated" {
  type      = "Microsoft.EventGrid/namespaces@2025-02-15"
  name      = "example-mqtt"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard"
      capacity = 1
    }
    properties = {
      topicSpacesConfiguration = {
        state = "Enabled"
      }
    }
  }
}

resource "azapi_resource" "pull" {
  type      = "Microsoft.EventGrid/namespaces@2025-02-15"
  name      = "example-pull"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard"
      capacity = 1
    }
    properties = {
      topicSpacesConfiguration = {
        state = "Disabled"
      }
    }
  }
}

resource "azapi_resource" "anywhere" {
  type      = "Microsoft.DataFactory/factories/integrationRuntimes@2018-06-01"
  name      = "anywhere"
  parent_id = azapi_resource.factory.id
  body = {
    properties = {
      type           = "Managed"
      typeProperties = {}
    }
  }
}

resource "azapi_resource" "data" {
  type      = "Microsoft.Storage/storageAccounts@2024-01-01"
  name      = "exampledata"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "StorageV2"
    sku = {
      name = "Standard_LRS"
    }
    properties = {
      accessTier = "Hot"
    }
  }
}

resource "azapi_resource" "data_files" {
  type      = "Microsoft.Storage/storageAccounts/fileServices@2024-01-01"
  name      = "default"
  parent_id = azapi_resource.data.id
  body = {
    properties = {
    }
  }
}

resource "azapi_resource" "archive" {
  type      = "Microsoft.Storage/storageAccounts/fileServices/shares@2024-01-01"
  name      = "archive"
  parent_id = azapi_resource.data_files.id
  body = {
    properties = {
      shareQuota = 100
      accessTier = "cool"
    }
  }
}

resource "azapi_resource" "data_queues" {
  type      = "Microsoft.Storage/storageAccounts/queueServices@2024-01-01"
  name      = "default"
  parent_id = azapi_resource.data.id
  body = {
    properties = {
    }
  }
}

resource "azapi_resource" "jobs" {
  type      = "Microsoft.Storage/storageAccounts/queueServices/queues@2024-01-01"
  name      = "jobs"
  parent_id = azapi_resource.data_queues.id
  body = {
    properties = {
    }
  }
}

resource "azapi_resource" "data_tables" {
  type      = "Microsoft.Storage/storageAccounts/tableServices@2024-01-01"
  name      = "default"
  parent_id = azapi_resource.data.id
  body = {
    properties = {
    }
  }
}

resource "azapi_resource" "people" {
  type      = "Microsoft.Storage/storageAccounts/tableServices/tables@2024-01-01"
  name      = "people"
  parent_id = azapi_resource.data_tables.id
  body = {
    properties = {
    }
  }
}

resource "azapi_resource" "reached" {
  type      = "Microsoft.Insights/webtests@2022-06-15"
  name      = "example-reached"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "ping"
    properties = {
      Name               = "reached"
      SyntheticMonitorId = "reached"
      Kind               = "ping"
      Locations = [
        {
          Id = "emea-nl-ams-azr"
        },
      ]
    }
  }
}

resource "azapi_resource" "checkout" {
  type      = "Microsoft.Insights/webtests@2022-06-15"
  name      = "example-checkout"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "standard"
    properties = {
      Name               = "checkout"
      SyntheticMonitorId = "checkout"
      Kind               = "standard"
      Enabled            = true
      Frequency          = 900
      Locations = [
        {
          Id = "emea-nl-ams-azr"
        },
      ]
    }
  }
}

# A Standard_S1 service starts with one unit.
resource "azapi_resource" "one" {
  type      = "Microsoft.SignalRService/signalR@2024-03-01"
  name      = "example-one"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard_S1"
    }
    properties = {
    }
  }
}

resource "azapi_resource" "hundred" {
  type      = "Microsoft.SignalRService/signalR@2024-03-01"
  name      = "example-hundred"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Premium_P2"
      capacity = 100
    }
    properties = {
    }
  }
}

resource "azapi_resource" "sockets" {
  type      = "Microsoft.SignalRService/webPubSub@2024-03-01"
  name      = "example-sockets"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Premium_P2"
    }
    properties = {
    }
  }
}

resource "azapi_resource" "sockets_one" {
  type      = "Microsoft.SignalRService/webPubSub@2024-03-01"
  name      = "example-sockets-one"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard_S1"
    }
    properties = {
    }
  }
}

resource "azapi_resource" "sockets_hundred" {
  type      = "Microsoft.SignalRService/webPubSub@2024-03-01"
  name      = "example-sockets-hundred"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Premium_P2"
      capacity = 100
    }
    properties = {
    }
  }
}

# Its plan by the name of the SKU alone.
resource "azapi_resource" "pages" {
  type      = "Microsoft.Web/staticSites@2024-11-01"
  name      = "example-pages"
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
