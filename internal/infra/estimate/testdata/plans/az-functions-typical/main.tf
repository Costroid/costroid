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

resource "azurerm_service_plan" "jobs" {
  name                = "jobs"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Windows"
  sku_name            = "Y1"
}

resource "azurerm_windows_function_app" "jobs" {
  name                       = "example-jobs"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  service_plan_id            = azurerm_service_plan.jobs.id
  storage_account_name       = "example"
  storage_account_access_key = "aW52ZW50ZWQ="
  site_config {}
}

resource "azurerm_service_plan" "orders" {
  name                = "orders"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "FC1"
}

# Three instances of 4 GB are always ready.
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
  instance_memory_in_mb       = 4096
  always_ready {
    name           = "http"
    instance_count = 2
  }
  always_ready {
    name           = "blob"
    instance_count = 1
  }
  site_config {}
}

resource "azurerm_service_plan" "mail" {
  name                = "mail"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "FC1"
}

# Runs on demand alone.
resource "azurerm_function_app_flex_consumption" "mail" {
  name                        = "example-mail"
  resource_group_name         = azurerm_resource_group.main.name
  location                    = azurerm_resource_group.main.location
  service_plan_id             = azurerm_service_plan.mail.id
  storage_container_type      = "blobContainer"
  storage_container_endpoint  = "https://example.blob.core.windows.net/code"
  storage_authentication_type = "SystemAssignedIdentity"
  runtime_name                = "node"
  runtime_version             = "20"
  site_config {}
}

resource "azurerm_service_plan" "site" {
  name                = "site"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "B1"
}

resource "azurerm_linux_web_app" "site" {
  name                = "example-site"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  service_plan_id     = azurerm_service_plan.site.id
  site_config {}
}
