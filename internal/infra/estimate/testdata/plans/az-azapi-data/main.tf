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

resource "azapi_resource" "sql" {
  type      = "Microsoft.Sql/servers@2023-08-01"
  name      = "example-sql"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      version            = "12.0"
      administratorLogin = "example"
    }
  }
}

# The size of a SKU may stand in its capacity, or in its name.
resource "azapi_resource" "orders" {
  type      = "Microsoft.Sql/servers/databases@2023-08-01"
  name      = "orders"
  parent_id = azapi_resource.sql.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "GP_Gen5"
      tier     = "GeneralPurpose"
      family   = "Gen5"
      capacity = 4
    }
    properties = {
      maxSizeBytes                     = 107374182400
      zoneRedundant                    = true
      requestedBackupStorageRedundancy = "Zone"
    }
  }
}

resource "azapi_resource" "stock" {
  type      = "Microsoft.Sql/servers/databases@2023-08-01"
  name      = "stock"
  parent_id = azapi_resource.sql.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "BC_Gen5_2"
    }
    properties = {
      maxSizeBytes  = 34359738368
      licenseType   = "BasePrice"
      secondaryType = "Geo"
    }
  }
}

# 20 DTUs of the Standard tier are the objective S1.
resource "azapi_resource" "staging" {
  type      = "Microsoft.Sql/servers/databases@2023-08-01"
  name      = "staging"
  parent_id = azapi_resource.sql.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard"
      tier     = "Standard"
      capacity = 20
    }
  }
}

resource "azapi_resource" "pool" {
  type      = "Microsoft.Sql/servers/elasticPools@2023-08-01"
  name      = "pool"
  parent_id = azapi_resource.sql.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "GP_Gen5"
      tier     = "GeneralPurpose"
      capacity = 8
    }
    properties = {
      maxSizeBytes = 274877906944
    }
  }
}

resource "azapi_resource" "pooled" {
  type      = "Microsoft.Sql/servers/databases@2023-08-01"
  name      = "pooled"
  parent_id = azapi_resource.sql.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      elasticPoolId = azapi_resource.pool.id
    }
  }
}

resource "azapi_resource" "instance" {
  type      = "Microsoft.Sql/managedInstances@2023-08-01"
  name      = "example-instance"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "GP_G8IM"
    }
    properties = {
      vCores                           = 8
      storageSizeInGB                  = 64
      licenseType                      = "LicenseIncluded"
      requestedBackupStorageRedundancy = "Local"
    }
  }
}

resource "azapi_resource" "postgres" {
  type      = "Microsoft.DBforPostgreSQL/flexibleServers@2024-08-01"
  name      = "example-postgres"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard_D4ds_v5"
      tier = "GeneralPurpose"
    }
    properties = {
      version = "17"
      storage = {
        storageSizeGB = 128
      }
      backup = {
        geoRedundantBackup = "Disabled"
      }
      highAvailability = {
        mode = "ZoneRedundant"
      }
    }
  }
}

resource "azapi_resource" "mysql" {
  type      = "Microsoft.DBforMySQL/flexibleServers@2023-12-30"
  name      = "example-mysql"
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
        storageSizeGB = 64
        autoIoScaling = "Enabled"
      }
      highAvailability = {
        mode = "Disabled"
      }
    }
  }
}

resource "azapi_resource" "cache" {
  type      = "Microsoft.Cache/redis@2024-11-01"
  name      = "example-cache"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = {
        name     = "Premium"
        family   = "P"
        capacity = 1
      }
      shardCount         = 2
      replicasPerPrimary = 2
    }
  }
}

resource "azapi_resource" "fast" {
  type      = "Microsoft.Cache/redisEnterprise@2025-07-01"
  name      = "example-fast"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Balanced_B5"
    }
    properties = {
      highAvailability    = "Disabled"
      publicNetworkAccess = "Enabled"
    }
  }
}

resource "azapi_resource" "fast_data" {
  type      = "Microsoft.Cache/redisEnterprise/databases@2025-07-01"
  name      = "default"
  parent_id = azapi_resource.fast.id
  body = {
    properties = {
      clusteringPolicy = "OSSCluster"
    }
  }
}
