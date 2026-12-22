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

resource "azurerm_monitor_alert_prometheus_rule_group" "alerts" {
  name                = "alerts"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  interval            = "PT1M"
  scopes              = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Monitor/accounts/metrics"]

  rule {
    alert      = "Down"
    expression = "up == 0"
    severity   = 2
    for        = "PT5M"
  }
}

# What it records is taken in by the workspace.
resource "azurerm_monitor_alert_prometheus_rule_group" "records" {
  name                = "records"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  interval            = "PT1M"
  scopes              = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Monitor/accounts/metrics"]

  rule {
    record     = "job:requests:rate5m"
    expression = "sum by (job) (rate(requests_total[5m]))"
  }

  rule {
    alert      = "Down"
    expression = "up == 0"
    severity   = 2
    for        = "PT5M"
  }
}

resource "azurerm_monitor_alert_prometheus_rule_group" "resting" {
  name                = "resting"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  interval            = "PT1M"
  rule_group_enabled  = false
  scopes              = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Monitor/accounts/metrics"]

  rule {
    alert      = "Down"
    expression = "up == 0"
    severity   = 2
    for        = "PT5M"
  }
}

resource "azurerm_monitor_workspace" "later" {
  name                = "later"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
}

# The usage file states nothing of it, and only the apply tells its workspace.
resource "azurerm_monitor_alert_prometheus_rule_group" "unstated" {
  name                = "unstated"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  interval            = "PT1M"
  scopes              = [azurerm_monitor_workspace.later.id]

  rule {
    alert      = "Down"
    expression = "up == 0"
    severity   = 2
    for        = "PT5M"
  }
}
