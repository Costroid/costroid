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

resource "terraform_data" "known_later" {}

resource "azurerm_storage_account" "logs" {
  name                     = "examplelogs"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

# Whether it is on is not known until apply.
resource "azurerm_network_watcher_flow_log" "later" {
  name                 = "later"
  network_watcher_name = "existing"
  resource_group_name  = azurerm_resource_group.main.name
  location             = "West Europe"
  target_resource_id   = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/old"
  storage_account_id   = azurerm_storage_account.logs.id
  enabled              = length(terraform_data.known_later.id) > 0

  retention_policy {
    enabled = false
    days    = 0
  }
}

# Its watcher is not in the plan, and nothing else tells its region.
resource "azurerm_network_watcher_flow_log" "nowhere" {
  name                 = "nowhere"
  network_watcher_name = "existing"
  resource_group_name  = azurerm_resource_group.main.name
  target_resource_id   = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/old"
  storage_account_id   = azurerm_storage_account.logs.id
  enabled              = true

  retention_policy {
    enabled = false
    days    = 0
  }
}
