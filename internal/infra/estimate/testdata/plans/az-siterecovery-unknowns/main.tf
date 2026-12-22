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

resource "azurerm_recovery_services_vault" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = terraform_data.later.id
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

resource "azurerm_site_recovery_replicated_vm" "main" {
  name                                      = "main"
  resource_group_name                       = azurerm_resource_group.main.name
  recovery_vault_name                       = azurerm_recovery_services_vault.main.name
  source_recovery_fabric_name               = "west"
  source_vm_id                              = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Compute/virtualMachines/main"
  recovery_replication_policy_id            = azurerm_site_recovery_replication_policy.main.id
  source_recovery_protection_container_name = "west"
  target_resource_group_id                  = azurerm_resource_group.main.id
  target_recovery_fabric_id                 = azurerm_site_recovery_fabric.north.id
  target_recovery_protection_container_id   = azurerm_site_recovery_protection_container.north.id
}
