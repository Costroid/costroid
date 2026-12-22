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

resource "azurerm_virtual_network" "seed" {
  name                = "seed"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  address_space       = ["10.0.0.0/16"]
}

# The size is known after apply.
resource "azurerm_service_plan" "later" {
  name                = "later"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = length(azurerm_virtual_network.seed.id) > 0 ? "Y1" : "FC1"
}

resource "azurerm_service_plan" "orders" {
  name                = "orders"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "FC1"
}

# How many instances are always ready is known after apply.
resource "azurerm_function_app_flex_consumption" "orders" {
  name                        = "example-orders"
  resource_group_name         = azurerm_resource_group.main.name
  location                    = azurerm_resource_group.main.location
  service_plan_id             = azurerm_service_plan.orders.id
  storage_container_type      = "blobContainer"
  storage_container_endpoint  = "https://example.blob.core.windows.net/code"
  storage_authentication_type = "SystemAssignedIdentity"
  runtime_name                = "node"
  runtime_version             = "20"
  always_ready {
    name           = "http"
    instance_count = length(azurerm_virtual_network.seed.id) > 0 ? 2 : 1
  }
  site_config {}
}

resource "azurerm_service_plan" "idle" {
  name                = "idle"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "FC1"
}

# None is kept ready.
resource "azurerm_function_app_flex_consumption" "idle" {
  name                        = "example-idle"
  resource_group_name         = azurerm_resource_group.main.name
  location                    = azurerm_resource_group.main.location
  service_plan_id             = azurerm_service_plan.idle.id
  storage_container_type      = "blobContainer"
  storage_container_endpoint  = "https://example.blob.core.windows.net/code"
  storage_authentication_type = "SystemAssignedIdentity"
  runtime_name                = "node"
  runtime_version             = "20"
  always_ready {
    name           = "http"
    instance_count = 0
  }
  site_config {}
}

resource "azurerm_service_plan" "many" {
  name                = "many"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "FC1"
}

# Seven groups, one more than the estimate counts.
resource "azurerm_function_app_flex_consumption" "many" {
  name                        = "example-many"
  resource_group_name         = azurerm_resource_group.main.name
  location                    = azurerm_resource_group.main.location
  service_plan_id             = azurerm_service_plan.many.id
  storage_container_type      = "blobContainer"
  storage_container_endpoint  = "https://example.blob.core.windows.net/code"
  storage_authentication_type = "SystemAssignedIdentity"
  runtime_name                = "node"
  runtime_version             = "20"
  always_ready {
    name           = "http"
    instance_count = 1
  }
  always_ready {
    name           = "blob"
    instance_count = 1
  }
  always_ready {
    name           = "durable"
    instance_count = 1
  }
  always_ready {
    name           = "function:a"
    instance_count = 1
  }
  always_ready {
    name           = "function:b"
    instance_count = 1
  }
  always_ready {
    name           = "function:c"
    instance_count = 1
  }
  always_ready {
    name           = "function:d"
    instance_count = 1
  }
  site_config {}
}
