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
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
  address_space       = ["10.0.0.0/16"]
}

resource "azurerm_subnet" "main" {
  resource_group_name  = azurerm_resource_group.main.name
  name                 = "example"
  virtual_network_name = azurerm_virtual_network.main.name
  address_prefixes     = ["10.0.0.0/24"]
}

resource "azurerm_application_load_balancer" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-main"
}

resource "azurerm_application_load_balancer_frontend" "shop" {
  name                         = "example-shop"
  application_load_balancer_id = azurerm_application_load_balancer.main.id
}

resource "azurerm_application_load_balancer_frontend" "api" {
  name                         = "example-api"
  application_load_balancer_id = azurerm_application_load_balancer.main.id
}

resource "azurerm_application_load_balancer_subnet_association" "main" {
  name                         = "example-main"
  application_load_balancer_id = azurerm_application_load_balancer.main.id
  subnet_id                    = azurerm_subnet.main.id
}

# Its WAF policy raises the price of every part.
resource "azurerm_application_load_balancer" "waf" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-waf"
}

resource "azurerm_web_application_firewall_policy" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"

  managed_rules {
    managed_rule_set {
      type    = "OWASP"
      version = "3.2"
    }
  }
}

resource "azurerm_application_load_balancer_security_policy" "main" {
  name                               = "example"
  location                           = azurerm_resource_group.main.location
  application_load_balancer_id       = azurerm_application_load_balancer.waf.id
  web_application_firewall_policy_id = azurerm_web_application_firewall_policy.main.id
}

resource "azurerm_application_load_balancer_frontend" "waf" {
  name                         = "example-waf"
  application_load_balancer_id = azurerm_application_load_balancer.waf.id
}

resource "azurerm_application_load_balancer_subnet_association" "waf" {
  name                         = "example-waf"
  application_load_balancer_id = azurerm_application_load_balancer.waf.id
  subnet_id                    = azurerm_subnet.main.id
}
