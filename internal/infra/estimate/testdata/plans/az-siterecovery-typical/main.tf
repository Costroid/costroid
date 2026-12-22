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

resource "azurerm_recovery_services_vault" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  sku                 = "Standard"
}

resource "azurerm_site_recovery_fabric" "north" {
  name                = "north"
  resource_group_name = azurerm_resource_group.main.name
  recovery_vault_name = azurerm_recovery_services_vault.main.name
  location            = "North Europe"
}

resource "azurerm_site_recovery_protection_container" "north" {
  name                 = "north"
  resource_group_name  = azurerm_resource_group.main.name
  recovery_vault_name  = azurerm_recovery_services_vault.main.name
  recovery_fabric_name = azurerm_site_recovery_fabric.north.name
}

resource "azurerm_site_recovery_replication_policy" "main" {
  name                                                 = "daily"
  resource_group_name                                  = azurerm_resource_group.main.name
  recovery_vault_name                                  = azurerm_recovery_services_vault.main.name
  recovery_point_retention_in_minutes                  = 1440
  application_consistent_snapshot_frequency_in_minutes = 240
}

resource "azurerm_site_recovery_replicated_vm" "web" {
  name                                      = "web"
  resource_group_name                       = azurerm_resource_group.main.name
  recovery_vault_name                       = azurerm_recovery_services_vault.main.name
  source_recovery_fabric_name               = "west"
  source_vm_id                              = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/web"
  recovery_replication_policy_id            = azurerm_site_recovery_replication_policy.main.id
  source_recovery_protection_container_name = "west"
  target_resource_group_id                  = azurerm_resource_group.main.id
  target_recovery_fabric_id                 = azurerm_site_recovery_fabric.north.id
  target_recovery_protection_container_id   = azurerm_site_recovery_protection_container.north.id
}

resource "azurerm_site_recovery_replicated_vm" "data" {
  name                                      = "data"
  resource_group_name                       = azurerm_resource_group.main.name
  recovery_vault_name                       = azurerm_recovery_services_vault.main.name
  source_recovery_fabric_name               = "west"
  source_vm_id                              = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/data"
  recovery_replication_policy_id            = azurerm_site_recovery_replication_policy.main.id
  source_recovery_protection_container_name = "west"
  target_resource_group_id                  = azurerm_resource_group.main.id
  target_recovery_fabric_id                 = azurerm_site_recovery_fabric.north.id
  target_recovery_protection_container_id   = azurerm_site_recovery_protection_container.north.id
}

resource "azurerm_recovery_services_vault" "office" {
  name                = "example-office"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard"
}

resource "azurerm_site_recovery_vmware_replicated_vm" "files" {
  name                            = "files"
  recovery_vault_id               = azurerm_recovery_services_vault.office.id
  source_vm_name                  = "files"
  appliance_name                  = "example"
  recovery_replication_policy_id  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.RecoveryServices/vaults/example-office/replicationPolicies/daily"
  physical_server_credential_name = "example"
  target_resource_group_id        = azurerm_resource_group.main.id
  target_vm_name                  = "files"
  default_log_storage_account_id  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/examplelogs"
  default_recovery_disk_type      = "Standard_LRS"
}
