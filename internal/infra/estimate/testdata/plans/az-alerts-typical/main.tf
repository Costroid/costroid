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

resource "azurerm_log_analytics_workspace" "main" {
  name                = "main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "PerGB2018"
}

resource "azurerm_application_insights" "app" {
  name                = "app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  application_type    = "web"
  workspace_id        = azurerm_log_analytics_workspace.main.id
}

# Two metrics of three VMs: six time series.
resource "azurerm_monitor_metric_alert" "fleet" {
  name                     = "fleet"
  resource_group_name      = azurerm_resource_group.main.name
  scopes                   = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/a", "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/b", "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/c"]
  target_resource_type     = "Microsoft.Compute/virtualMachines"
  target_resource_location = "westeurope"

  criteria {
    metric_namespace = "Microsoft.Compute/virtualMachines"
    metric_name      = "Percentage CPU"
    aggregation      = "Average"
    operator         = "GreaterThan"
    threshold        = 80
  }

  criteria {
    metric_namespace = "Microsoft.Compute/virtualMachines"
    metric_name      = "Available Memory Percentage"
    aggregation      = "Average"
    operator         = "GreaterThan"
    threshold        = 80
  }
}

resource "azurerm_monitor_metric_alert" "learned" {
  name                     = "learned"
  resource_group_name      = azurerm_resource_group.main.name
  scopes                   = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/a", "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/b"]
  target_resource_type     = "Microsoft.Compute/virtualMachines"
  target_resource_location = "westeurope"

  dynamic_criteria {
    metric_namespace  = "Microsoft.Compute/virtualMachines"
    metric_name       = "Percentage CPU"
    aggregation       = "Average"
    operator          = "GreaterThan"
    alert_sensitivity = "Medium"
  }
}

# Every VM of the resource group.
resource "azurerm_monitor_metric_alert" "group" {
  name                     = "group"
  resource_group_name      = azurerm_resource_group.main.name
  scopes                   = [azurerm_resource_group.main.id]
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

resource "azurerm_monitor_metric_alert" "split" {
  name                = "split"
  resource_group_name = azurerm_resource_group.main.name
  scopes              = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/a"]

  criteria {
    metric_namespace = "Microsoft.Compute/virtualMachines"
    metric_name      = "Percentage CPU"
    aggregation      = "Average"
    operator         = "GreaterThan"
    threshold        = 80

    dimension {
      name     = "LUN"
      operator = "Include"
      values   = ["0", "1", "2"]
    }
  }
}

resource "azurerm_monitor_metric_alert" "split_untold" {
  name                = "split_untold"
  resource_group_name = azurerm_resource_group.main.name
  scopes              = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/a"]

  dynamic_criteria {
    metric_namespace  = "Microsoft.Compute/virtualMachines"
    metric_name       = "Percentage CPU"
    aggregation       = "Average"
    operator          = "GreaterThan"
    alert_sensitivity = "Medium"

    dimension {
      name     = "LUN"
      operator = "Include"
      values   = ["*"]
    }
  }
}

resource "azurerm_monitor_metric_alert" "disks_untold" {
  name                = "disks_untold"
  resource_group_name = azurerm_resource_group.main.name
  scopes              = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/a"]

  criteria {
    metric_namespace = "Microsoft.Compute/virtualMachines"
    metric_name      = "Percentage CPU"
    aggregation      = "Average"
    operator         = "GreaterThan"
    threshold        = 80

    dimension {
      name     = "LUN"
      operator = "Include"
      values   = ["*"]
    }
  }
}

resource "azurerm_monitor_metric_alert" "group_untold" {
  name                     = "group_untold"
  resource_group_name      = azurerm_resource_group.main.name
  scopes                   = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example"]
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

resource "azurerm_monitor_metric_alert" "web" {
  name                = "web"
  resource_group_name = azurerm_resource_group.main.name
  scopes              = [azurerm_application_insights.app.id]

  criteria {
    metric_namespace = "Microsoft.Compute/virtualMachines"
    metric_name      = "Percentage CPU"
    aggregation      = "Average"
    operator         = "GreaterThan"
    threshold        = 80
  }

  criteria {
    metric_namespace = "Microsoft.Compute/virtualMachines"
    metric_name      = "Available Memory Percentage"
    aggregation      = "Average"
    operator         = "GreaterThan"
    threshold        = 80
  }
}

resource "azurerm_monitor_metric_alert" "outage" {
  name                = "outage"
  resource_group_name = azurerm_resource_group.main.name
  scopes              = [azurerm_application_insights.app.id]

  application_insights_web_test_location_availability_criteria {
    web_test_id           = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Insights/webTests/home"
    component_id          = azurerm_application_insights.app.id
    failed_location_count = 2
  }
}

resource "azurerm_monitor_metric_alert" "off" {
  name                = "off"
  resource_group_name = azurerm_resource_group.main.name
  scopes              = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/a"]
  enabled             = false

  criteria {
    metric_namespace = "Microsoft.Compute/virtualMachines"
    metric_name      = "Percentage CPU"
    aggregation      = "Average"
    operator         = "GreaterThan"
    threshold        = 80
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "errors" {
  name                 = "errors"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  scopes               = [azurerm_log_analytics_workspace.main.id]
  severity             = 2
  evaluation_frequency = "PT1M"
  window_duration      = "PT15M"

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "by_role" {
  name                 = "by_role"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  scopes               = [azurerm_log_analytics_workspace.main.id]
  severity             = 2
  evaluation_frequency = "PT5M"
  window_duration      = "PT15M"

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5

    dimension {
      name     = "cloud_RoleName"
      operator = "Include"
      values   = ["*"]
    }
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "one_role" {
  name                 = "one_role"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  scopes               = [azurerm_log_analytics_workspace.main.id]
  severity             = 2
  evaluation_frequency = "PT5M"
  window_duration      = "PT15M"

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5

    dimension {
      name     = "cloud_RoleName"
      operator = "Include"
      values   = ["*"]
    }
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "by_role_untold" {
  name                 = "by_role_untold"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  scopes               = [azurerm_log_analytics_workspace.main.id]
  severity             = 2
  evaluation_frequency = "PT15M"
  window_duration      = "PT15M"

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5

    dimension {
      name     = "cloud_RoleName"
      operator = "Include"
      values   = ["*"]
    }
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "by_resource" {
  name                 = "by_resource"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  scopes               = [azurerm_log_analytics_workspace.main.id]
  severity             = 2
  evaluation_frequency = "PT10M"
  window_duration      = "PT15M"

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5
    resource_id_column      = "_ResourceId"
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "by_vm_untold" {
  name                  = "by_vm_untold"
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  scopes                = [azurerm_resource_group.main.id]
  severity              = 2
  evaluation_frequency  = "PT5M"
  window_duration       = "PT15M"
  target_resource_types = ["Microsoft.Compute/virtualMachines"]

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "hourly" {
  name                 = "hourly"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  scopes               = [azurerm_log_analytics_workspace.main.id]
  severity             = 2
  evaluation_frequency = "PT1H"
  window_duration      = "P1D"

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert_v2" "muted" {
  name                 = "muted"
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  scopes               = [azurerm_log_analytics_workspace.main.id]
  severity             = 2
  evaluation_frequency = "PT5M"
  window_duration      = "PT15M"
  enabled              = false

  criteria {
    query                   = "requests | where success == false"
    time_aggregation_method = "Count"
    operator                = "GreaterThan"
    threshold               = 5
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert" "slow_requests" {
  name                = "slow_requests"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  data_source_id      = azurerm_log_analytics_workspace.main.id
  query               = "requests | where success == false"
  frequency           = 5
  time_window         = 60

  action {
    action_group = [azurerm_monitor_action_group.oncall.id]
  }

  trigger {
    operator  = "GreaterThan"
    threshold = 3
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert" "ten" {
  name                = "ten"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  data_source_id      = azurerm_log_analytics_workspace.main.id
  query               = "requests | where success == false"
  frequency           = 10
  time_window         = 60

  action {
    action_group = [azurerm_monitor_action_group.oncall.id]
  }

  trigger {
    operator  = "GreaterThan"
    threshold = 3
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert" "by_computer" {
  name                = "by_computer"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  data_source_id      = azurerm_log_analytics_workspace.main.id
  query               = "requests | where success == false"
  frequency           = 15
  time_window         = 60

  action {
    action_group = [azurerm_monitor_action_group.oncall.id]
  }

  trigger {
    operator  = "GreaterThan"
    threshold = 3

    metric_trigger {
      metric_trigger_type = "Total"
      operator            = "GreaterThan"
      threshold           = 1
      metric_column       = "Computer"
    }
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert" "one_computer" {
  name                = "one_computer"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  data_source_id      = azurerm_log_analytics_workspace.main.id
  query               = "requests | where success == false"
  frequency           = 15
  time_window         = 60

  action {
    action_group = [azurerm_monitor_action_group.oncall.id]
  }

  trigger {
    operator  = "GreaterThan"
    threshold = 3

    metric_trigger {
      metric_trigger_type = "Total"
      operator            = "GreaterThan"
      threshold           = 1
      metric_column       = "Computer"
    }
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert" "by_computer_untold" {
  name                = "by_computer_untold"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  data_source_id      = azurerm_log_analytics_workspace.main.id
  query               = "requests | where success == false"
  frequency           = 5
  time_window         = 60

  action {
    action_group = [azurerm_monitor_action_group.oncall.id]
  }

  trigger {
    operator  = "GreaterThan"
    threshold = 3

    metric_trigger {
      metric_trigger_type = "Total"
      operator            = "GreaterThan"
      threshold           = 1
      metric_column       = "Computer"
    }
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert" "daily" {
  name                = "daily"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  data_source_id      = azurerm_log_analytics_workspace.main.id
  query               = "requests | where success == false"
  frequency           = 1440
  time_window         = 60

  action {
    action_group = [azurerm_monitor_action_group.oncall.id]
  }

  trigger {
    operator  = "GreaterThan"
    threshold = 3
  }
}

resource "azurerm_monitor_scheduled_query_rules_alert" "retired" {
  name                = "retired"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  data_source_id      = azurerm_log_analytics_workspace.main.id
  query               = "requests | where success == false"
  frequency           = 10
  time_window         = 60
  enabled             = false

  action {
    action_group = [azurerm_monitor_action_group.oncall.id]
  }

  trigger {
    operator  = "GreaterThan"
    threshold = 3
  }
}

resource "azurerm_monitor_action_group" "oncall" {
  name                = "oncall"
  resource_group_name = azurerm_resource_group.main.name
  short_name          = "oncall"

  email_receiver {
    name          = "team"
    email_address = "team@example.com"
  }

  webhook_receiver {
    name        = "chat"
    service_uri = "https://example.com/chat"
  }

  sms_receiver {
    name         = "phone"
    country_code = "49"
    phone_number = "1605550123"
  }
}

resource "azurerm_monitor_action_group" "tickets" {
  name                = "tickets"
  resource_group_name = azurerm_resource_group.main.name
  short_name          = "tickets"

  webhook_receiver {
    name        = "tickets"
    service_uri = "https://example.com/tickets"
  }
}

resource "azurerm_monitor_action_group" "secure" {
  name                = "secure"
  resource_group_name = azurerm_resource_group.main.name
  short_name          = "secure"

  webhook_receiver {
    name        = "secure"
    service_uri = "https://example.com/secure"

    aad_auth {
      object_id = "00000000-0000-0000-0000-000000000001"
    }
  }
}

resource "azurerm_monitor_activity_log_alert" "deletions" {
  name                = "deletions"
  resource_group_name = azurerm_resource_group.main.name
  location            = "global"
  scopes              = [azurerm_resource_group.main.id]

  criteria {
    category       = "Administrative"
    operation_name = "Microsoft.Resources/subscriptions/resourceGroups/delete"
  }
}
