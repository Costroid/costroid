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

resource "terraform_data" "input" {
  input = { enabled = true, frequency = "PT5M", minutes = 5, place = "westeurope", type = "Microsoft.Compute/virtualMachines", vm = "vm" }
}

resource "azurerm_log_analytics_workspace" "main" {
  name                = "main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "PerGB2018"
}

resource "azurerm_monitor_metric_alert" "enabled_later" {
  name                = "enabled_later"
  resource_group_name = azurerm_resource_group.main.name
  scopes              = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/a"]
  enabled             = terraform_data.input.output.enabled

  criteria {
    metric_namespace = "Microsoft.Compute/virtualMachines"
    metric_name      = "Percentage CPU"
    aggregation      = "Average"
    operator         = "GreaterThan"
    threshold        = 80
  }
}

resource "azurerm_monitor_metric_alert" "scope_later" {
  name                     = "scope_later"
  resource_group_name      = azurerm_resource_group.main.name
  scopes                   = [terraform_data.input.output.vm, "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/a"]
  target_resource_type     = "Microsoft.Compute/virtualMachines"
  target_resource_location = "westeurope"

  criteria {
    metric_namespace = "Microsoft.Compute/virtualMachines"
    metric_name      = "Percentage CPU"
    aggregation      = "Average"
    operator         = "GreaterThan"
    threshold        = 80
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "interval_later" {
  name                 = "interval_later"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  scopes               = [azurerm_log_analytics_workspace.main.id]
  severity             = 2
  evaluation_frequency = terraform_data.input.output.frequency
  window_duration      = "PT15M"

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "placeless" {
  name                 = "placeless"
  resource_group_name  = azurerm_resource_group.main.name
  location             = terraform_data.input.output.place
  scopes               = [azurerm_log_analytics_workspace.main.id]
  severity             = 2
  evaluation_frequency = "PT5M"
  window_duration      = "PT15M"

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "elsewhere" {
  name                 = "elsewhere"
  resource_group_name  = azurerm_resource_group.main.name
  location             = "francecentral"
  scopes               = [azurerm_log_analytics_workspace.main.id]
  severity             = 2
  evaluation_frequency = "PT5M"
  window_duration      = "PT15M"

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "enabled_later" {
  name                 = "enabled_later"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  scopes               = [azurerm_resource_group.main.id]
  severity             = 2
  evaluation_frequency = "PT5M"
  window_duration      = "PT15M"
  enabled              = terraform_data.input.output.enabled

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert" "enabled_later" {
  name                = "enabled_later"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  data_source_id      = azurerm_log_analytics_workspace.main.id
  query               = "requests | where success == false"
  frequency           = 5
  time_window         = 60
  enabled             = terraform_data.input.output.enabled

  action {
    action_group = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Insights/actionGroups/oncall"]
  }

  trigger {
    operator  = "GreaterThan"
    threshold = 3
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert" "interval_later" {
  name                = "interval_later"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  data_source_id      = azurerm_log_analytics_workspace.main.id
  query               = "requests | where success == false"
  frequency           = terraform_data.input.output.minutes
  time_window         = 60

  action {
    action_group = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Insights/actionGroups/oncall"]
  }

  trigger {
    operator  = "GreaterThan"
    threshold = 3
  }
}
