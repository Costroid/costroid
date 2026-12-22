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
  input = { enabled = true, kind = "multistep", place = "westeurope", frequency = 600, account = "account" }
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

resource "azurerm_key_vault" "main" {
  name                       = "main"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  tenant_id                  = "00000000-0000-0000-0000-000000000002"
  sku_name                   = "standard"
  rbac_authorization_enabled = true
}

resource "azurerm_application_insights_standard_web_test" "placeless" {
  name                    = "placeless"
  resource_group_name     = azurerm_resource_group.main.name
  location                = terraform_data.input.output.place
  application_insights_id = azurerm_application_insights.app.id
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]
  enabled                 = true

  request {
    url = "https://example.com"
  }
}

resource "azurerm_application_insights_standard_web_test" "interval_later" {
  name                    = "interval_later"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]
  enabled                 = true
  frequency               = terraform_data.input.output.frequency

  request {
    url = "https://example.com"
  }
}

resource "azurerm_application_insights_web_test" "kind_later" {
  name                    = "kind_later"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  kind                    = terraform_data.input.output.kind
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]
  configuration           = "<WebTest></WebTest>"
  enabled                 = true
}

resource "azurerm_monitor_diagnostic_setting" "account_later" {
  name               = "account_later"
  target_resource_id = azurerm_key_vault.main.id
  storage_account_id = terraform_data.input.output.account

  enabled_log {
    category = "AuditEvent"
  }
}

resource "azurerm_application_insights_standard_web_test" "enabled_later" {
  name                    = "enabled_later"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]
  enabled                 = terraform_data.input.output.enabled

  request {
    url = "https://example.com"
  }
}

resource "azurerm_application_insights_web_test" "enabled_later" {
  name                    = "enabled_later"
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  application_insights_id = azurerm_application_insights.app.id
  kind                    = "multistep"
  geo_locations           = ["emea-nl-ams-azr", "emea-gb-db3-azr", "us-va-ash-azr"]
  configuration           = "<WebTest></WebTest>"
  enabled                 = terraform_data.input.output.enabled
}
