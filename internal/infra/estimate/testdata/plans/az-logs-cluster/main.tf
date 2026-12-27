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

resource "azurerm_log_analytics_cluster" "main" {
  name                = "main"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  size_gb             = 100

  identity {
    type = "SystemAssigned"
  }
}

# The linked service moves what the workspace takes in to the cluster's bill.
resource "azurerm_log_analytics_workspace" "linked" {
  name                = "linked"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  retention_in_days   = 90
}

resource "azurerm_log_analytics_linked_service" "cluster" {
  resource_group_name = azurerm_resource_group.main.name
  workspace_id        = azurerm_log_analytics_workspace.linked.id
  write_access_id     = azurerm_log_analytics_cluster.main.id
}

resource "azurerm_log_analytics_workspace" "alone" {
  name                = "alone"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
}
