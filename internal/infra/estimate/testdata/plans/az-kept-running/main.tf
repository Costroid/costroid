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

# terraform.tfstate has a value for each setting that this configuration no
# longer states: the tier, the IOPS and throughput, and the replicas.
resource "azurerm_managed_disk" "faster" {
  name                 = "faster"
  resource_group_name  = "example"
  location             = "westeurope"
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = 128
}

resource "azurerm_managed_disk" "busy" {
  name                 = "busy"
  resource_group_name  = "example"
  location             = "westeurope"
  storage_account_type = "PremiumV2_LRS"
  create_option        = "Empty"
  disk_size_gb         = 128
  zone                 = "1"
}

resource "azurerm_redis_cache" "sessions" {
  name                = "costroid-example-sessions"
  resource_group_name = "example"
  location            = "westeurope"
  capacity            = 1
  family              = "P"
  sku_name            = "Premium"
}
