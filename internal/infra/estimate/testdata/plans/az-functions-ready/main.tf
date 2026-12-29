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


# Azure keeps as many instances as the app that asks for the most.
resource "azurerm_service_plan" "orders" {
  name                         = "orders"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  os_type                      = "Linux"
  sku_name                     = "EP2"
  maximum_elastic_worker_count = 10
}

resource "azurerm_linux_function_app" "orders" {
  name                       = "example-orders"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  service_plan_id            = azurerm_service_plan.orders.id
  storage_account_name       = "example"
  storage_account_access_key = "aW52ZW50ZWQ="

  site_config {
    elastic_instance_minimum = 5
  }
}

resource "azurerm_linux_function_app" "reports" {
  name                       = "example-reports"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  service_plan_id            = azurerm_service_plan.orders.id
  storage_account_name       = "example"
  storage_account_access_key = "aW52ZW50ZWQ="

  site_config {
    elastic_instance_minimum = 2
  }
}

# The plan itself asks for more than its app.
resource "azurerm_service_plan" "mail" {
  name                         = "mail"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  os_type                      = "Windows"
  sku_name                     = "EP2"
  worker_count                 = 3
  maximum_elastic_worker_count = 10
}

resource "azurerm_windows_function_app" "mail" {
  name                       = "example-mail"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  service_plan_id            = azurerm_service_plan.mail.id
  storage_account_name       = "example"
  storage_account_access_key = "aW52ZW50ZWQ="

  site_config {
    elastic_instance_minimum = 2
  }
}
