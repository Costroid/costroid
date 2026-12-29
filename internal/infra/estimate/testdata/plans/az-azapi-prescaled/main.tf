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

# Azure's API takes the rules in the body of the load balancer itself. Five are
# Eight of the ten instances the firewall keeps are charged by the hour: two
# are in the price of every firewall.
resource "azapi_resource" "edge" {
  type      = "Microsoft.Network/azureFirewalls@2024-05-01"
  name      = "edge"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = {
        name = "AZFW_VNet"
        tier = "Standard"
      }
      autoscaleConfiguration = {
        minCapacity = 10
        maxCapacity = 20
      }
    }
  }
}

resource "azapi_resource" "hub" {
  type      = "Microsoft.Network/azureFirewalls@2024-05-01"
  name      = "hub"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = {
        name = "AZFW_Hub"
        tier = "Premium"
      }
      autoscaleConfiguration = {
        minCapacity = 3
        maxCapacity = 3
      }
    }
  }
}

# No fewer than the two that every firewall runs.
resource "azapi_resource" "least" {
  type      = "Microsoft.Network/azureFirewalls@2024-05-01"
  name      = "least"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = {
        name = "AZFW_VNet"
        tier = "Standard"
      }
      autoscaleConfiguration = {
        minCapacity = 2
        maxCapacity = 10
      }
    }
  }
}

resource "azapi_resource" "functions" {
  type      = "Microsoft.Web/serverfarms@2024-11-01"
  name      = "functions"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "elastic"
    sku = {
      name = "EP2"
      tier = "ElasticPremium"
    }
    properties = {
      maximumElasticWorkerCount = 10
      reserved                  = true
    }
  }
}

resource "azapi_resource" "orders" {
  type      = "Microsoft.Web/sites@2024-11-01"
  name      = "example-orders"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "functionapp,linux"
    properties = {
      serverFarmId = azapi_resource.functions.id
      siteConfig = {
        minimumElasticInstanceCount = 5
      }
    }
  }
}
