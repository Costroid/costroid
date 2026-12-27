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

resource "terraform_data" "late" {
  input = "late"
}

resource "azurerm_mssql_server_security_alert_policy" "late" {
  resource_group_name = azurerm_resource_group.main.name
  server_name         = "invented"
  state               = terraform_data.late.output == "late" ? "Enabled" : "Disabled"
}

resource "azurerm_security_center_storage_defender" "late" {
  storage_account_id                 = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/invented"
  malware_scanning_on_upload_enabled = terraform_data.late.output == "late"
}
