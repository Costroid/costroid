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
# in its price, and this one has six.
resource "azapi_resource" "edge" {
  type      = "Microsoft.Network/loadBalancers@2024-05-01"
  name      = "edge"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard"
      tier = "Regional"
    }
    properties = {
      loadBalancingRules = [
        {
          name = "web"
          properties = {
            protocol     = "Tcp"
            frontendPort = 80
            backendPort  = 80
          }
        },
        {
          name = "secure"
          properties = {
            protocol     = "Tcp"
            frontendPort = 443
            backendPort  = 443
          }
        },
        {
          name = "api"
          properties = {
            protocol     = "Tcp"
            frontendPort = 8443
            backendPort  = 8443
          }
        },
        {
          name = "mail"
          properties = {
            protocol     = "Tcp"
            frontendPort = 25
            backendPort  = 25
          }
        },
        {
          name = "mails"
          properties = {
            protocol     = "Tcp"
            frontendPort = 465
            backendPort  = 465
          }
        },
      ]
      outboundRules = [
        {
          name = "out"
          properties = {
            protocol = "All"
            frontendIPConfigurations = [
              { id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/loadBalancers/edge/frontendIPConfigurations/out" },
            ]
            backendAddressPool = {
              id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/loadBalancers/edge/backendAddressPools/app"
            }
          }
        },
      ]
    }
  }
}

resource "azapi_resource" "images" {
  type      = "Microsoft.ContainerRegistry/registries@2025-11-01"
  name      = "exampleimages"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Standard"
    }
    properties = {
      adminUserEnabled = false
    }
  }
}

resource "azapi_resource" "site" {
  type      = "Microsoft.Web/serverfarms@2024-11-01"
  name      = "example-site"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "linux"
    sku = {
      name     = "P1V3"
      tier     = "PremiumV3"
      capacity = 3
    }
    properties = {
      reserved = true
    }
  }
}

# A plan that does not say it is of Linux is of Windows, with one instance.
resource "azapi_resource" "jobs" {
  type      = "Microsoft.Web/serverfarms@2024-11-01"
  name      = "example-jobs"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "S1"
    }
  }
}

resource "azapi_resource" "web" {
  type      = "Microsoft.Web/sites@2024-11-01"
  name      = "example-web"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "app,linux"
    properties = {
      serverFarmId = azapi_resource.site.id
      httpsOnly    = true
    }
  }
}
