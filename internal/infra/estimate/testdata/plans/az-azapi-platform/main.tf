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

resource "azapi_resource" "apps" {
  type      = "Microsoft.App/managedEnvironments@2025-01-01"
  name      = "example-apps"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      workloadProfiles = [
        {
          name                = "Consumption"
          workloadProfileType = "Consumption"
        },
        {
          name                = "steady"
          workloadProfileType = "D4"
          minimumCount        = 1
          maximumCount        = 3
        },
      ]
    }
  }
}

resource "azapi_resource" "api" {
  type      = "Microsoft.App/containerApps@2025-01-01"
  name      = "example-api"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      environmentId = azapi_resource.apps.id
      configuration = {
        activeRevisionsMode = "Single"
        ingress = {
          external   = true
          targetPort = 8080
        }
      }
      template = {
        containers = [
          {
            name  = "api"
            image = "mcr.microsoft.com/k8se/quickstart:latest"
            resources = {
              cpu    = 0.5
              memory = "1Gi"
            }
          },
          {
            name  = "proxy"
            image = "mcr.microsoft.com/k8se/quickstart:latest"
            resources = {
              cpu    = 0.25
              memory = "0.5Gi"
            }
          },
        ]
        scale = {
          minReplicas = 2
          maxReplicas = 10
        }
      }
    }
  }
}

# The environment pays for the instances this one runs on.
resource "azapi_resource" "worker" {
  type      = "Microsoft.App/containerApps@2025-01-01"
  name      = "example-worker"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      managedEnvironmentId = azapi_resource.apps.id
      workloadProfileName  = "steady"
      template = {
        containers = [
          {
            name  = "worker"
            image = "mcr.microsoft.com/k8se/quickstart:latest"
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

resource "azapi_resource" "unsized" {
  type      = "Microsoft.App/containerApps@2025-01-01"
  name      = "example-unsized"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      environmentId = azapi_resource.apps.id
      template = {
        containers = [
          {
            name  = "app"
            image = "mcr.microsoft.com/k8se/quickstart:latest"
          },
        ]
        scale = {
          minReplicas = 1
        }
      }
    }
  }
}

resource "azapi_resource" "nightly" {
  type      = "Microsoft.App/jobs@2025-01-01"
  name      = "example-nightly"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      environmentId = azapi_resource.apps.id
      configuration = {
        triggerType    = "Schedule"
        replicaTimeout = 1800
        scheduleTriggerConfig = {
          cronExpression = "0 2 * * *"
        }
      }
      template = {
        containers = [
          {
            name  = "job"
            image = "mcr.microsoft.com/k8se/quickstart:latest"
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
