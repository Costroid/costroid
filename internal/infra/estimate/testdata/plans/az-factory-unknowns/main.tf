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

resource "azurerm_data_factory" "main" {
  name                = "example-factory"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
}

# The size is not known until apply.
resource "azurerm_data_factory_integration_runtime_azure_ssis" "size" {
  name            = "size"
  data_factory_id = azurerm_data_factory.main.id
  location        = "West Europe"
  node_size       = length(terraform_data.known_later.id) > 0 ? "Standard_D4_v3" : "Standard_D2_v3"
}

# Neither the compute type nor the network is known until apply.
resource "azurerm_data_factory_integration_runtime_azure" "later" {
  name                    = "later"
  data_factory_id = azurerm_data_factory.main.id
  location                = "West Europe"
  compute_type            = length(terraform_data.known_later.id) > 0 ? "MemoryOptimized" : "General"
  virtual_network_enabled = length(terraform_data.known_later.id) > 0
}

# The factory is not in the plan, so its region is not known.
resource "azurerm_data_factory_integration_runtime_self_hosted" "elsewhere" {
  name            = "elsewhere"
  data_factory_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.DataFactory/factories/other"
}
