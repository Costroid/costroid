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

# A value the plan does not know until apply.
resource "terraform_data" "later" {
  input = "x"
}

resource "azurerm_bot_service_azure_bot" "main" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-main"
  location                = "global"
  microsoft_app_type      = "SingleTenant"
  microsoft_app_tenant_id = "00000000-0000-0000-0000-000000000000"
  microsoft_app_id        = "00000000-0000-0000-0000-000000000000"
  sku                     = "S1"
}

resource "azurerm_bot_service_azure_bot" "quiet" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-quiet"
  location                = "global"
  microsoft_app_type      = "SingleTenant"
  microsoft_app_tenant_id = "00000000-0000-0000-0000-000000000000"
  microsoft_app_id        = "00000000-0000-0000-0000-000000000000"
  sku                     = "S1"
}

resource "azurerm_bot_service_azure_bot" "free" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-free"
  location                = "global"
  microsoft_app_type      = "SingleTenant"
  microsoft_app_tenant_id = "00000000-0000-0000-0000-000000000000"
  microsoft_app_id        = "00000000-0000-0000-0000-000000000000"
  sku                     = "F0"
}

resource "azurerm_bot_service_azure_bot" "sku_later" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-sku-later"
  location                = "global"
  microsoft_app_type      = "SingleTenant"
  microsoft_app_tenant_id = "00000000-0000-0000-0000-000000000000"
  microsoft_app_id        = "00000000-0000-0000-0000-000000000000"
  sku                     = terraform_data.later.output
}

resource "azurerm_bot_channels_registration" "main" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-main"
  location                = "global"
  microsoft_app_type      = "SingleTenant"
  microsoft_app_tenant_id = "00000000-0000-0000-0000-000000000000"
  microsoft_app_id        = "00000000-0000-0000-0000-000000000000"
  sku                     = "S1"
}

resource "azurerm_bot_channels_registration" "quiet" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-quiet"
  location                = "global"
  microsoft_app_type      = "SingleTenant"
  microsoft_app_tenant_id = "00000000-0000-0000-0000-000000000000"
  microsoft_app_id        = "00000000-0000-0000-0000-000000000000"
  sku                     = "S1"
}

resource "azurerm_bot_channels_registration" "free" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-free"
  location                = "global"
  microsoft_app_type      = "SingleTenant"
  microsoft_app_tenant_id = "00000000-0000-0000-0000-000000000000"
  microsoft_app_id        = "00000000-0000-0000-0000-000000000000"
  sku                     = "F0"
}

resource "azurerm_bot_web_app" "main" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-main"
  location                = "global"
  microsoft_app_type      = "SingleTenant"
  microsoft_app_tenant_id = "00000000-0000-0000-0000-000000000000"
  microsoft_app_id        = "00000000-0000-0000-0000-000000000000"
  sku                     = "S1"
}

resource "azurerm_bot_web_app" "quiet" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-quiet"
  location                = "global"
  microsoft_app_type      = "SingleTenant"
  microsoft_app_tenant_id = "00000000-0000-0000-0000-000000000000"
  microsoft_app_id        = "00000000-0000-0000-0000-000000000000"
  sku                     = "S1"
}

resource "azurerm_bot_web_app" "free" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-free"
  location                = "global"
  microsoft_app_type      = "SingleTenant"
  microsoft_app_tenant_id = "00000000-0000-0000-0000-000000000000"
  microsoft_app_id        = "00000000-0000-0000-0000-000000000000"
  sku                     = "F0"
}

resource "azurerm_bot_channel_ms_teams" "main" {
  resource_group_name = azurerm_resource_group.main.name
  bot_name            = azurerm_bot_service_azure_bot.main.name
  location            = azurerm_bot_service_azure_bot.main.location
}

resource "azurerm_communication_service" "main" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "example-main"
  data_location       = "Europe"
}

resource "azurerm_communication_service" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "example-quiet"
  data_location       = "Europe"
}

resource "azurerm_email_communication_service" "main" {
  resource_group_name = azurerm_resource_group.main.name
  name                = "example"
  data_location       = "Europe"
}

resource "azurerm_log_analytics_workspace" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
}

resource "azurerm_storage_account" "main" {
  name                     = "examplemain"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

resource "azurerm_log_analytics_data_export_rule" "main" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-main"
  workspace_resource_id   = azurerm_log_analytics_workspace.main.id
  destination_resource_id = azurerm_storage_account.main.id
  table_names             = ["Heartbeat"]
}

resource "azurerm_log_analytics_data_export_rule" "quiet" {
  resource_group_name     = azurerm_resource_group.main.name
  name                    = "example-quiet"
  workspace_resource_id   = azurerm_log_analytics_workspace.main.id
  destination_resource_id = azurerm_storage_account.main.id
  table_names             = ["Event"]
}
