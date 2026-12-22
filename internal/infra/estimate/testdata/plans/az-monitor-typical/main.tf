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

resource "azurerm_storage_account" "archive" {
  name                     = "archive"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

resource "azurerm_storage_account" "north" {
  name                     = "north"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = "northeurope"
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

resource "azurerm_key_vault" "main" {
  name                       = "main"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  tenant_id                  = "00000000-0000-0000-0000-000000000002"
  sku_name                   = "standard"
  rbac_authorization_enabled = true
}

resource "azurerm_monitor_diagnostic_setting" "audit" {
  name                       = "audit"
  target_resource_id         = azurerm_key_vault.main.id
  log_analytics_workspace_id = azurerm_log_analytics_workspace.main.id

  enabled_log {
    category = "AuditEvent"
  }
}

resource "azurerm_monitor_diagnostic_setting" "kept" {
  name                       = "kept"
  target_resource_id         = azurerm_key_vault.main.id
  log_analytics_workspace_id = azurerm_log_analytics_workspace.main.id
  storage_account_id         = azurerm_storage_account.archive.id

  enabled_log {
    category = "AuditEvent"
  }
}

resource "azurerm_monitor_diagnostic_setting" "kept_north" {
  name               = "kept_north"
  target_resource_id = azurerm_key_vault.main.id
  storage_account_id = azurerm_storage_account.north.id

  enabled_log {
    category = "AuditEvent"
  }
}

resource "azurerm_monitor_diagnostic_setting" "untold" {
  name               = "untold"
  target_resource_id = azurerm_key_vault.main.id
  storage_account_id = azurerm_storage_account.archive.id

  enabled_log {
    category = "AuditEvent"
  }
}

resource "azurerm_monitor_diagnostic_setting" "streamed" {
  name                           = "streamed"
  target_resource_id             = azurerm_key_vault.main.id
  eventhub_authorization_rule_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.EventHub/namespaces/logs/authorizationRules/send"

  enabled_log {
    category = "AuditEvent"
  }
}

resource "azurerm_application_insights_standard_web_test" "home" {
  name                    = "home"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]
  enabled                 = true

  request {
    url = "https://example.com"
  }
}

resource "azurerm_application_insights_standard_web_test" "checkout" {
  name                    = "checkout"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  geo_locations           = ["emea-nl-ams-azr"]
  enabled                 = true
  frequency               = 900

  request {
    url = "https://example.com"
  }
}

# The provider creates a test disabled unless the plan turns it on.
resource "azurerm_application_insights_standard_web_test" "unsaid" {
  name                    = "unsaid"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]

  request {
    url = "https://example.com"
  }
}

resource "azurerm_application_insights_standard_web_test" "off" {
  name                    = "off"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]
  enabled                 = false

  request {
    url = "https://example.com"
  }
}

resource "azurerm_application_insights_web_test" "ping" {
  name                    = "ping"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  kind                    = "ping"
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]
  configuration           = "<WebTest></WebTest>"
  enabled                 = true
}

resource "azurerm_application_insights_web_test" "login" {
  name                    = "login"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  kind                    = "multistep"
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]
  configuration           = "<WebTest></WebTest>"
  enabled                 = true
}

resource "azurerm_application_insights_web_test" "login_off" {
  name                    = "login_off"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  kind                    = "multistep"
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]
  configuration           = "<WebTest></WebTest>"
}
