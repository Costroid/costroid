terraform {
  required_providers {
    azapi = { source = "Azure/azapi", version = "2.14.0" }
  }
}

# The plan beside this file is written by hand, from the schema of azapi 2.14.0:
# to plan an update, the provider reads the resource from Azure.
# Every resource is there, and the change writes its body again.
provider "azapi" {
  subscription_id = "00000000-0000-0000-0000-000000000000"
  tenant_id       = "00000000-0000-0000-0000-000000000000"
}

# Twice the size.
resource "azapi_resource" "data" {
  type      = "Microsoft.Compute/disks@2024-03-02"
  name      = "data"
  parent_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example"
  location  = "westeurope"
  body = {
    sku = {
      name = "Premium_LRS"
    }
    properties = {
      diskSizeGB = 1024
      creationData = {
        createOption = "Empty"
      }
    }
  }
}

# Another version of the API alone changes no cost.
resource "azapi_resource" "jump" {
  type      = "Microsoft.Network/bastionHosts@2025-05-01"
  name      = "jump"
  parent_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example"
  location  = "westeurope"
  body = {
    sku = {
      name = "Standard"
    }
    properties = {
      scaleUnits = 2
    }
  }
}

resource "azapi_resource" "address" {
  type      = "Microsoft.Network/publicIPAddresses@2024-05-01"
  name      = "address"
  parent_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example"
  location  = "westeurope"
  body = {
    sku = {
      name = "Standard"
      tier = "Global"
    }
    properties = {
      publicIPAllocationMethod = "Static"
    }
  }
}
