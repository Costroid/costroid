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

resource "azurerm_data_factory" "main" {
  name                            = "example-factory"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  managed_virtual_network_enabled = true
}

resource "azurerm_data_factory_pipeline" "load" {
  name            = "load"
  data_factory_id = azurerm_data_factory.main.id
}

resource "azurerm_data_factory_trigger_schedule" "nightly" {
  name            = "nightly"
  data_factory_id = azurerm_data_factory.main.id
  pipeline_name   = azurerm_data_factory_pipeline.load.name
  interval        = 1
  frequency       = "Day"
}

resource "azurerm_data_factory_linked_service_web" "source" {
  name                = "source"
  data_factory_id = azurerm_data_factory.main.id
  authentication_type = "Anonymous"
  url                 = "https://example.com"
}

resource "azurerm_data_factory_dataset_http" "orders" {
  name                = "orders"
  data_factory_id = azurerm_data_factory.main.id
  linked_service_name = azurerm_data_factory_linked_service_web.source.name
}

# It runs in the factory's region.
resource "azurerm_data_factory_integration_runtime_azure" "resolved" {
  name             = "resolved"
  data_factory_id = azurerm_data_factory.main.id
  location         = "AutoResolve"
}

# In a managed virtual network, with memory for its data flows.
resource "azurerm_data_factory_integration_runtime_azure" "private" {
  name                    = "private"
  data_factory_id = azurerm_data_factory.main.id
  location                = "West Europe"
  compute_type            = "MemoryOptimized"
  core_count              = 16
  virtual_network_enabled = true
}

resource "azurerm_data_factory_integration_runtime_azure" "compute" {
  name            = "compute"
  data_factory_id = azurerm_data_factory.main.id
  location        = "West Europe"
  compute_type    = "ComputeOptimized"
}

# No usage is stated of these two.
resource "azurerm_data_factory_integration_runtime_azure" "idle" {
  name            = "idle"
  data_factory_id = azurerm_data_factory.main.id
  location        = "West Europe"
}

resource "azurerm_data_factory_integration_runtime_self_hosted" "spare" {
  name            = "spare"
  data_factory_id = azurerm_data_factory.main.id
}

resource "azurerm_data_factory_integration_runtime_self_hosted" "office" {
  name            = "office"
  data_factory_id = azurerm_data_factory.main.id
}

resource "azurerm_data_factory_integration_runtime_azure_ssis" "packages" {
  name            = "packages"
  data_factory_id = azurerm_data_factory.main.id
  location        = "West Europe"
  node_size       = "Standard_D4_v3"
  number_of_nodes = 2
}

# The customer's own licence, and a catalog whose database Azure creates.
resource "azurerm_data_factory_integration_runtime_azure_ssis" "licensed" {
  name            = "licensed"
  data_factory_id = azurerm_data_factory.main.id
  location        = "West Europe"
  node_size       = "Standard_E8_v3"
  edition         = "Enterprise"
  license_type    = "BasePrice"

  catalog_info {
    server_endpoint = "example.database.windows.net"
    pricing_tier    = "S1"
  }
}

# No usage is stated.
resource "azurerm_data_factory_integration_runtime_azure_ssis" "quiet" {
  name            = "quiet"
  data_factory_id = azurerm_data_factory.main.id
  location        = "West Europe"
  node_size       = "Standard_D2_v3"
}
