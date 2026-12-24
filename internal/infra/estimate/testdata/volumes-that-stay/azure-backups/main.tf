terraform {
  required_providers {
    azurerm = { source = "hashicorp/azurerm" }
  }
}
provider "azurerm" {
  subscription_id                 = "00000000-0000-0000-0000-000000000000"
  tenant_id                       = "00000000-0000-0000-0000-000000000000"
  use_msi                         = true
  msi_endpoint                    = "http://127.0.0.1:8799/metadata/identity/oauth2/token"
  resource_provider_registrations = "none"
  features {
    recovery_service {
      vm_backup_stop_protection_and_retain_data_on_destroy = true
    }
  }
}
resource "azurerm_recovery_services_vault" "main" {
  name                = "main"
  location            = "westeurope"
  resource_group_name = "shop"
  sku                 = "Standard"
}
