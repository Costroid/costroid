terraform {
  required_providers {
    azapi = { source = "Azure/azapi", version = "2.14.0" }
  }
}

# The plan beside this file is written by hand, from the schema of azapi 2.14.0:
# no run of the provider made it.
# What the plan does not tell, or tells in a form no price reads, is named.
provider "azapi" {
  subscription_id = "00000000-0000-0000-0000-000000000000"
  tenant_id       = "00000000-0000-0000-0000-000000000000"
}

data "azapi_resource" "shared" {
  type                   = "Microsoft.Resources/resourceGroups@2024-03-01"
  name                   = "shared"
  response_export_values = ["*"]
  depends_on             = [azapi_resource.main]
}

resource "azapi_resource" "main" {
  type     = "Microsoft.Resources/resourceGroups@2024-03-01"
  name     = "example"
  location = "westeurope"
}

# The whole body waits for the apply.
resource "azapi_resource" "body_later" {
  type      = "Microsoft.Network/publicIPAddresses@2024-05-01"
  name      = "body_later"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body      = data.azapi_resource.shared.output.address
}

resource "azapi_resource" "properties_later" {
  type      = "Microsoft.KeyVault/vaults@2023-07-01"
  name      = "properties_later"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = data.azapi_resource.shared.output.vault
  }
}

resource "azapi_resource" "sku_later" {
  type      = "Microsoft.Storage/storageAccounts@2024-01-01"
  name      = "examplelater"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    kind = "StorageV2"
    sku = {
      name = data.azapi_resource.shared.output.sku
    }
    properties = {}
  }
}

resource "azapi_resource" "size_later" {
  type      = "Microsoft.Compute/disks@2024-03-02"
  name      = "size_later"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name = "Premium_LRS"
    }
    properties = {
      diskSizeGB = data.azapi_resource.shared.output.size
      creationData = {
        createOption = "Empty"
      }
    }
  }
}

# The first versions of the API have no SKU.
resource "azapi_resource" "no_sku" {
  type      = "Microsoft.Network/publicIPAddresses@2015-06-15"
  name      = "no_sku"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      publicIPAllocationMethod = "Dynamic"
    }
  }
}

# A tier this release does not know.
resource "azapi_resource" "new_sku" {
  type      = "Microsoft.Network/azureFirewalls@2024-05-01"
  name      = "new_sku"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      sku = {
        name = "AZFW_VNet"
        tier = "Invented"
      }
    }
  }
}

# The first major version of the provider took the body as a text.
resource "azapi_resource" "text_body" {
  type      = "Microsoft.Network/bastionHosts@2024-05-01"
  name      = "text_body"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body      = jsonencode({ sku = { name = "Basic" } })
}

resource "azapi_resource" "here" {
  type      = "Microsoft.Network/virtualNetworks@2024-05-01"
  name      = "here"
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

resource "azapi_resource" "to_elsewhere" {
  type      = "Microsoft.Network/virtualNetworks/virtualNetworkPeerings@2024-07-01"
  name      = "to_elsewhere"
  parent_id = azapi_resource.here.id
  body = {
    properties = {
      remoteVirtualNetwork = {
        id = data.azapi_resource.shared.output.network
      }
    }
  }
}

resource "azapi_resource" "audit" {
  type      = "Microsoft.Insights/diagnosticSettings@2021-05-01-preview"
  name      = "audit"
  parent_id = azapi_resource.properties_later.id
  body = {
    properties = {
      storageAccountId = data.azapi_resource.shared.output.account
      logs = [
        {
          categoryGroup = "audit"
          enabled       = true
        },
      ]
    }
  }
}

resource "azapi_resource" "audit_later" {
  type      = "Microsoft.Insights/diagnosticSettings@2021-05-01-preview"
  name      = "audit_later"
  parent_id = azapi_resource.properties_later.id
  body = {
    properties = data.azapi_resource.shared.output.settings
  }
}

# A deployment of a template with a resource in it.
resource "azapi_resource" "template" {
  type      = "Microsoft.Resources/deployments@2025-04-01"
  name      = "template"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      mode = "Incremental"
      template = {
        contentVersion = "1.0.0.0"
        resources = [
          {
            type       = "Microsoft.Network/publicIPAddresses"
            apiVersion = "2024-05-01"
            name       = "inner"
            location   = "westeurope"
          },
        ]
      }
    }
  }
}

resource "azapi_resource" "template_later" {
  type      = "Microsoft.Resources/deployments@2025-04-01"
  name      = "template_later"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    properties = {
      mode     = "Incremental"
      template = data.azapi_resource.shared.output.template
    }
  }
}

# A type with no translation yet.
resource "azapi_resource" "unread" {
  type      = "Microsoft.Purview/accounts@2021-12-01"
  name      = "unread"
  parent_id = azapi_resource.main.id
  location  = azapi_resource.main.location
  body = {
    sku = {
      name     = "Standard"
      capacity = 1
    }
  }
}

# It sets what the price of a disk reads.
resource "azapi_update_resource" "larger" {
  type        = "Microsoft.Compute/disks@2024-03-02"
  resource_id = data.azapi_resource.shared.output.disk
  body = {
    sku = {
      name = "Premium_ZRS"
    }
  }
}

resource "azapi_resource_action" "start" {
  type        = "Microsoft.Network/azureFirewalls@2024-05-01"
  resource_id = azapi_resource.new_sku.id
  action      = "learnedIPPrefixes"
  method      = "POST"
}
