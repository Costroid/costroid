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

# Its samples are in the usage file.
resource "azurerm_monitor_workspace" "busy" {
  name                = "busy"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
}

# No one states what this one takes in.
resource "azurerm_monitor_workspace" "quiet" {
  name                = "quiet"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
}

# What its queries read is charged on the workspace.
resource "azurerm_monitor_alert_prometheus_rule_group" "nodes" {
  name                = "nodes"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  scopes              = [azurerm_monitor_workspace.busy.id]
  interval            = "PT1M"

  rule {
    alert      = "NodeIsDown"
    expression = "up{job=\"node\"} == 0"
    for        = "PT5M"
    severity   = 2
  }
}
