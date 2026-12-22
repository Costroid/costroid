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

# The child is checked every 10 seconds, by HTTPS.
resource "azurerm_traffic_manager_profile" "child" {
  name                   = "example-child"
  resource_group_name    = azurerm_resource_group.main.name
  traffic_routing_method = "Weighted"

  dns_config {
    relative_name = "example-child"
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

resource "azurerm_traffic_manager_azure_endpoint" "west" {
  name               = "west"
  profile_id         = azurerm_traffic_manager_profile.child.id
  target_resource_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/sites/west"
}

resource "azurerm_traffic_manager_azure_endpoint" "steady" {
  name                 = "steady"
  profile_id           = azurerm_traffic_manager_profile.child.id
  target_resource_id   = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/sites/steady"
  always_serve_enabled = true
}

resource "azurerm_traffic_manager_azure_endpoint" "spare" {
  name               = "spare"
  profile_id         = azurerm_traffic_manager_profile.child.id
  target_resource_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/sites/spare"
  enabled            = false
}

resource "azurerm_traffic_manager_external_endpoint" "partner" {
  name       = "partner"
  profile_id = azurerm_traffic_manager_profile.child.id
  target     = "shop.example.com"
}

resource "azurerm_traffic_manager_external_endpoint" "app" {
  name       = "app"
  profile_id = azurerm_traffic_manager_profile.child.id
  target     = "example.azurewebsites.net"
}

resource "azurerm_traffic_manager_external_endpoint" "fixed" {
  name                 = "fixed"
  profile_id           = azurerm_traffic_manager_profile.child.id
  target               = "static.example.com"
  always_serve_enabled = true
}

resource "azurerm_traffic_manager_external_endpoint" "old" {
  name       = "old"
  profile_id = azurerm_traffic_manager_profile.child.id
  target     = "old.example.com"
  enabled    = false
}

resource "azurerm_traffic_manager_profile" "parent" {
  name                   = "example-parent"
  resource_group_name    = azurerm_resource_group.main.name
  traffic_routing_method = "Weighted"
  traffic_view_enabled   = true

  dns_config {
    relative_name = "example-parent"
    ttl           = 60
  }

  monitor_config {
    protocol = "HTTP"
    port     = 80
    path     = "/"
  }
}

resource "azurerm_traffic_manager_nested_endpoint" "child" {
  name                    = "child"
  profile_id              = azurerm_traffic_manager_profile.parent.id
  target_resource_id      = azurerm_traffic_manager_profile.child.id
  minimum_child_endpoints = 1
}

resource "azurerm_traffic_manager_nested_endpoint" "resting" {
  name                    = "resting"
  profile_id              = azurerm_traffic_manager_profile.parent.id
  target_resource_id      = azurerm_traffic_manager_profile.child.id
  minimum_child_endpoints = 1
  enabled                 = false
}

# Its endpoints are not checked.
resource "azurerm_traffic_manager_profile" "paused" {
  name                   = "example-paused"
  resource_group_name    = azurerm_resource_group.main.name
  traffic_routing_method = "Weighted"
  profile_status         = "Disabled"

  dns_config {
    relative_name = "example-paused"
    ttl           = 60
  }

  monitor_config {
    protocol = "HTTPS"
    port     = 443
    path     = "/"
  }
}

resource "azurerm_traffic_manager_azure_endpoint" "paused" {
  name               = "paused"
  profile_id         = azurerm_traffic_manager_profile.paused.id
  target_resource_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/sites/paused"
}

resource "azurerm_traffic_manager_nested_endpoint" "paused" {
  name                    = "paused"
  profile_id              = azurerm_traffic_manager_profile.paused.id
  target_resource_id      = azurerm_traffic_manager_profile.child.id
  minimum_child_endpoints = 1
}
