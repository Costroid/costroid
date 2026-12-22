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

resource "terraform_data" "later" {
}

resource "azurerm_recovery_services_vault" "mode" {
  name                = "example-mode"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard"
  storage_mode_type = terraform_data.later.id
}

resource "azurerm_backup_protected_vm" "mode" {
  resource_group_name = azurerm_resource_group.main.name
  recovery_vault_name = azurerm_recovery_services_vault.mode.name
  source_vm_id        = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/mode"
  backup_policy_id    = azurerm_backup_policy_vm.main.id
}

resource "azurerm_backup_container_storage_account" "mode" {
  resource_group_name = azurerm_resource_group.main.name
  recovery_vault_name = azurerm_recovery_services_vault.mode.name
  storage_account_id  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplemode"
}

resource "azurerm_recovery_services_vault" "across" {
  name                = "example-across"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard"
  cross_region_restore_enabled = terraform_data.later.id == ""
}

resource "azurerm_backup_protected_vm" "across" {
  resource_group_name = azurerm_resource_group.main.name
  recovery_vault_name = azurerm_recovery_services_vault.across.name
  source_vm_id        = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/across"
  backup_policy_id    = azurerm_backup_policy_vm.main.id
}

resource "azurerm_backup_container_storage_account" "across" {
  resource_group_name = azurerm_resource_group.main.name
  recovery_vault_name = azurerm_recovery_services_vault.across.name
  storage_account_id  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/exampleacross"
}

resource "azurerm_recovery_services_vault" "place" {
  name                = "example-place"
  resource_group_name = azurerm_resource_group.main.name
  location            = terraform_data.later.id
  sku                 = "Standard"
}

resource "azurerm_backup_protected_vm" "place" {
  resource_group_name = azurerm_resource_group.main.name
  recovery_vault_name = azurerm_recovery_services_vault.place.name
  source_vm_id        = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/place"
  backup_policy_id    = azurerm_backup_policy_vm.main.id
}

resource "azurerm_backup_policy_vm" "main" {
  name                = "daily"
  resource_group_name = azurerm_resource_group.main.name
  recovery_vault_name = azurerm_recovery_services_vault.mode.name

  backup {
    frequency = "Daily"
    time      = "23:00"
  }

  retention_daily {
    count = 30
  }
}

# Its vault is not in this plan.
resource "azurerm_backup_protected_vm" "elsewhere" {
  resource_group_name = azurerm_resource_group.main.name
  recovery_vault_name = "example-shared"
  source_vm_id        = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/elsewhere"
  backup_policy_id    = azurerm_backup_policy_vm.main.id
}
