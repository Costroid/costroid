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

resource "terraform_data" "later" {}

locals {
  # Known only once the apply runs.
  later = terraform_data.later.id
}

resource "azurerm_traffic_manager_profile" "main" {
  name                   = "example-main"
  resource_group_name    = azurerm_resource_group.main.name
  traffic_routing_method = "Weighted"
  profile_status         = local.later
  traffic_view_enabled   = local.later == "x"

  dns_config {
    relative_name = "example-main"
    ttl           = 60
  }

  monitor_config {
    protocol            = local.later
    port                = 80
    path                = "/"
    interval_in_seconds = local.later == "x" ? 10 : 30
  }
}

resource "azurerm_traffic_manager_azure_endpoint" "west" {
  name               = "west"
  profile_id         = azurerm_traffic_manager_profile.main.id
  target_resource_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/sites/west"
}

resource "azurerm_traffic_manager_external_endpoint" "office" {
  name       = "office"
  profile_id = azurerm_traffic_manager_profile.main.id
  target     = "www.example.com"
}

resource "azurerm_traffic_manager_nested_endpoint" "child" {
  name                    = "child"
  profile_id              = azurerm_traffic_manager_profile.main.id
  target_resource_id      = azurerm_traffic_manager_profile.plain.id
  minimum_child_endpoints = 1
}

resource "azurerm_traffic_manager_profile" "plain" {
  name                   = "example-plain"
  resource_group_name    = azurerm_resource_group.main.name
  traffic_routing_method = "Weighted"

  dns_config {
    relative_name = "example-plain"
    ttl           = 60
  }

  monitor_config {
    protocol = "HTTP"
    port     = 80
    path     = "/"
  }
}

resource "azurerm_traffic_manager_profile" "fast" {
  name                   = "example-fast"
  resource_group_name    = azurerm_resource_group.main.name
  traffic_routing_method = "Weighted"

  dns_config {
    relative_name = "example-fast"
    ttl           = 60
  }

  monitor_config {
    protocol            = "HTTPS"
    port                = 443
    path                = "/"
    interval_in_seconds = 10
    timeout_in_seconds  = 5
  }
}

resource "azurerm_traffic_manager_azure_endpoint" "switch" {
  name                 = "switch"
  profile_id           = azurerm_traffic_manager_profile.fast.id
  target_resource_id   = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/sites/switch"
  enabled              = local.later == "x"
  always_serve_enabled = local.later == "x"
}

resource "azurerm_traffic_manager_external_endpoint" "switch" {
  name                 = "switch"
  profile_id           = azurerm_traffic_manager_profile.fast.id
  target               = "www.example.net"
  enabled              = local.later == "x"
  always_serve_enabled = local.later == "x"
}

resource "azurerm_traffic_manager_nested_endpoint" "switch" {
  name                    = "switch"
  profile_id              = azurerm_traffic_manager_profile.fast.id
  target_resource_id      = azurerm_traffic_manager_profile.plain.id
  minimum_child_endpoints = 1
  enabled                 = local.later == "x"
}

resource "azurerm_traffic_manager_external_endpoint" "later" {
  name       = "later"
  profile_id = azurerm_traffic_manager_profile.plain.id
  target     = local.later
}

# Its profile is not in the plan.
resource "azurerm_traffic_manager_external_endpoint" "elsewhere" {
  name       = "elsewhere"
  profile_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/trafficManagerProfiles/shared"
  target     = "www.example.org"
}
