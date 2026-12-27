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

# The policies of the server and of the workspace are on, the instance's is off.
resource "azurerm_mssql_server_security_alert_policy" "on" {
  resource_group_name = azurerm_resource_group.main.name
  server_name         = "invented"
  state               = "Enabled"
}

resource "azurerm_mssql_server_security_alert_policy" "off" {
  resource_group_name = azurerm_resource_group.main.name
  server_name         = "invented-too"
  state               = "Disabled"
}

resource "azurerm_mssql_managed_instance_security_alert_policy" "off" {
  resource_group_name   = azurerm_resource_group.main.name
  managed_instance_name = "invented"
  enabled               = false
}

resource "azurerm_mssql_managed_instance_security_alert_policy" "on" {
  resource_group_name   = azurerm_resource_group.main.name
  managed_instance_name = "invented-too"
  enabled               = true
}

resource "azurerm_synapse_workspace_security_alert_policy" "on" {
  synapse_workspace_id = "${azurerm_resource_group.main.id}/providers/Microsoft.Synapse/workspaces/invented"
  policy_state         = "Enabled"
}

resource "azurerm_security_center_storage_defender" "scanned" {
  storage_account_id                 = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/invented"
  malware_scanning_on_upload_enabled = true
}

resource "azurerm_security_center_storage_defender" "quiet" {
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/quiet"
}

resource "azurerm_security_center_storage_defender" "plain" {
  storage_account_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/plain"
}
