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

resource "azurerm_automation_account" "main" {
  name                = "example-account"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku_name            = "Basic"
}

resource "azurerm_automation_account" "free" {
  name                = "example-free"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku_name            = "Free"
}

resource "azurerm_automation_runbook" "nightly" {
  name                    = "nightly"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  automation_account_name = azurerm_automation_account.main.name
  log_verbose             = false
  log_progress            = false
  runbook_type            = "PowerShell"
  content                 = "Write-Output done"
}

resource "azurerm_automation_hybrid_runbook_worker_group" "office" {
  name                    = "office"
  resource_group_name     = azurerm_resource_group.main.name
  automation_account_name = azurerm_automation_account.main.name
}

resource "azurerm_automation_watcher" "folder" {
  name                           = "folder"
  automation_account_id          = azurerm_automation_account.main.id
  location                       = azurerm_resource_group.main.location
  script_name                    = azurerm_automation_runbook.nightly.name
  script_run_on                  = azurerm_automation_hybrid_runbook_worker_group.office.name
  execution_frequency_in_seconds = 60
}
