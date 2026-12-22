terraform {
  required_providers {
    azurerm = { source = "hashicorp/azurerm", version = "5.16.0" }
  }
}

# No Azure account: the provider takes an unsigned token from
# scripts/infra-token, and the plan reads nothing from Azure.
provider "azurerm" {
  features {}
  subscription_id                 = "00000000-0000-0000-0000-000000000000"
  tenant_id                       = "00000000-0000-0000-0000-000000000000"
  use_msi                         = true
  msi_endpoint                    = "http://127.0.0.1:8799/metadata/identity/oauth2/token"
  resource_provider_registrations = "none"
}

resource "azurerm_resource_group" "main" {
  name     = "example"
  location = "West Europe"
}

resource "azurerm_virtual_network" "main" {
  name                = "main"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  address_space       = ["10.0.0.0/16"]
}

resource "azurerm_private_dns_resolver" "main" {
  name                = "main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  virtual_network_id  = azurerm_virtual_network.main.id
}

resource "azurerm_private_dns_resolver_inbound_endpoint" "main" {
  name                    = "main"
  private_dns_resolver_id = azurerm_private_dns_resolver.main.id
  location                = azurerm_resource_group.main.location

  ip_configurations {
    subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/inbound"
  }
}

resource "azurerm_private_dns_resolver_outbound_endpoint" "main" {
  name                    = "main"
  private_dns_resolver_id = azurerm_private_dns_resolver.main.id
  location                = azurerm_resource_group.main.location
  subnet_id               = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/outbound"
}

resource "azurerm_private_dns_resolver_dns_forwarding_ruleset" "main" {
  name                                       = "main"
  resource_group_name                        = azurerm_resource_group.main.name
  private_dns_resolver_outbound_endpoint_ids = [azurerm_private_dns_resolver_outbound_endpoint.main.id]
  location                                   = azurerm_resource_group.main.location
}

resource "azurerm_private_dns_resolver_forwarding_rule" "office" {
  name                      = "office"
  dns_forwarding_ruleset_id = azurerm_private_dns_resolver_dns_forwarding_ruleset.main.id
  domain_name               = "office.example.com."

  target_dns_servers {
    ip_address = "10.10.0.10"
  }
}

resource "azurerm_private_dns_resolver_virtual_network_link" "main" {
  name                      = "main"
  dns_forwarding_ruleset_id = azurerm_private_dns_resolver_dns_forwarding_ruleset.main.id
  virtual_network_id        = azurerm_virtual_network.main.id
}

# Microsoft's list of DNS zones does not name Italy North.
resource "azurerm_private_dns_resolver" "italy" {
  name                = "italy"
  resource_group_name = azurerm_resource_group.main.name
  location            = "Italy North"
  virtual_network_id  = azurerm_virtual_network.main.id
}

resource "azurerm_private_dns_resolver_inbound_endpoint" "italy" {
  name                    = "italy"
  private_dns_resolver_id = azurerm_private_dns_resolver.italy.id
  location                = "Italy North"

  ip_configurations {
    subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/inbound"
  }
}

resource "azurerm_private_dns_resolver_outbound_endpoint" "italy" {
  name                    = "italy"
  private_dns_resolver_id = azurerm_private_dns_resolver.italy.id
  location                = "Italy North"
  subnet_id               = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/outbound"
}

resource "azurerm_private_dns_resolver_dns_forwarding_ruleset" "italy" {
  name                                       = "italy"
  resource_group_name                        = azurerm_resource_group.main.name
  private_dns_resolver_outbound_endpoint_ids = [azurerm_private_dns_resolver_outbound_endpoint.italy.id]
  location                                   = "Italy North"
}

# Zones that the test prices do not hold.
resource "azurerm_private_dns_resolver_inbound_endpoint" "tokyo" {
  name                    = "tokyo"
  private_dns_resolver_id = azurerm_private_dns_resolver.italy.id
  location                = "Japan East"

  ip_configurations {
    subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/inbound"
  }
}

resource "azurerm_private_dns_resolver_inbound_endpoint" "qatar" {
  name                    = "qatar"
  private_dns_resolver_id = azurerm_private_dns_resolver.italy.id
  location                = "Qatar Central"

  ip_configurations {
    subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/inbound"
  }
}

resource "azurerm_private_dns_resolver_inbound_endpoint" "delhi" {
  name                    = "delhi"
  private_dns_resolver_id = azurerm_private_dns_resolver.italy.id
  location                = "Indonesia Central"

  ip_configurations {
    subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/inbound"
  }
}
