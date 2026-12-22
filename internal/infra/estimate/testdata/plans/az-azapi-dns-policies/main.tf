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
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  name = "example"
  location = "westeurope"
}

resource "azapi_resource" "policy" {
  type = "Microsoft.Network/dnsResolverPolicies@2025-05-01"
  name = "example"
  parent_id = azapi_resource.main.id
  location = azapi_resource.main.location
  body = {
    properties = {
    }
  }
}

# Its queries are not in the usage file.
resource "azapi_resource" "quiet" {
  type = "Microsoft.Network/dnsResolverPolicies@2025-05-01"
  name = "example-quiet"
  parent_id = azapi_resource.main.id
  location = azapi_resource.main.location
  body = {
    properties = {
    }
  }
}

resource "azapi_resource" "blocked" {
  type = "Microsoft.Network/dnsResolverDomainLists@2025-05-01"
  name = "example-blocked"
  parent_id = azapi_resource.main.id
  location = azapi_resource.main.location
  body = {
    properties = {
      domains = ["malicious.contoso.com.", "exploit.adatum.com.", "*.example.org."]
    }
  }
}

resource "azapi_resource" "single" {
  type = "Microsoft.Network/dnsResolverDomainLists@2025-05-01"
  name = "example-single"
  parent_id = azapi_resource.main.id
  location = azapi_resource.main.location
  body = {
    properties = {
      domains = ["malicious.contoso.com."]
    }
  }
}

# A list filled from a file. The usage file states its domains.
resource "azapi_resource" "feed" {
  type = "Microsoft.Network/dnsResolverDomainLists@2025-05-01"
  name = "example-feed"
  parent_id = azapi_resource.main.id
  location = azapi_resource.main.location
  body = {
    properties = {
    }
  }
}

resource "azapi_resource" "unstated" {
  type = "Microsoft.Network/dnsResolverDomainLists@2025-05-01"
  name = "example-unstated"
  parent_id = azapi_resource.main.id
  location = azapi_resource.main.location
  body = {
    properties = {
    }
  }
}

# Its domains wait for the apply.
resource "azapi_resource" "later" {
  type = "Microsoft.Network/dnsResolverDomainLists@2025-05-01"
  name = "example-later"
  parent_id = azapi_resource.main.id
  location = azapi_resource.main.location
  body = {
    properties = {
      domains = azapi_resource.blocked.output.properties.domains
    }
  }
}

resource "azapi_resource" "block" {
  type = "Microsoft.Network/dnsResolverPolicies/dnsSecurityRules@2025-05-01"
  name = "block"
  parent_id = azapi_resource.policy.id
  location = azapi_resource.main.location
  body = {
    properties = {
      priority = 100
      action = {
        actionType = "Block"
      }
      dnsSecurityRuleState = "Enabled"
      dnsResolverDomainLists = [
        {
          id = azapi_resource.blocked.id
        },
      ]
    }
  }
}

resource "azapi_resource" "link" {
  type = "Microsoft.Network/dnsResolverPolicies/virtualNetworkLinks@2025-05-01"
  name = "hub"
  parent_id = azapi_resource.policy.id
  location = azapi_resource.main.location
  body = {
    properties = {
      virtualNetwork = {
        id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/other/providers/Microsoft.Network/virtualNetworks/hub"
      }
    }
  }
}
