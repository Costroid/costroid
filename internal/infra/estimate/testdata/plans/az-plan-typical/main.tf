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

resource "azurerm_service_plan" "site" {
  name                = "site"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Windows"
  sku_name            = "S1"
  worker_count        = 3
}

resource "azurerm_service_plan" "test" {
  name                = "test"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "B1"
  worker_count        = 1
}

# Premium v3 costs less than Standard on Linux, and more on Windows.
resource "azurerm_service_plan" "shop" {
  name                = "shop"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "S1"
  worker_count        = 2
}

resource "azurerm_service_plan" "try" {
  name                = "try"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Windows"
  sku_name            = "F1"
  worker_count        = 1
}

resource "azurerm_service_plan" "tryout" {
  name                = "tryout"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "F1"
  worker_count        = 1
}

resource "azurerm_service_plan" "dense" {
  name                = "dense"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "P1mv3"
  worker_count        = 2
}

resource "azurerm_service_plan" "newest" {
  name                = "newest"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Windows"
  sku_name            = "P2v4"
  worker_count        = 1
}

resource "azurerm_service_plan" "scaled" {
  name                = "scaled"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "P1v2"
  worker_count        = 2
}

resource "azurerm_monitor_autoscale_setting" "scaled" {
  name                = "scaled"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_service_plan.scaled.id

  profile {
    name = "default"
    capacity {
      default = 3
      minimum = 3
      maximum = 10
    }
  }
}

resource "azurerm_service_plan" "elastic" {
  name                            = "elastic"
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  os_type                         = "Linux"
  sku_name                        = "P0v3"
  worker_count                    = 2
  premium_plan_auto_scale_enabled = true
  maximum_elastic_worker_count    = 6
}

resource "azurerm_service_plan" "functions" {
  name                         = "functions"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  os_type                      = "Linux"
  sku_name                     = "EP2"
  worker_count                 = 1
  maximum_elastic_worker_count = 10
}

resource "azurerm_service_plan" "workflows" {
  name                = "workflows"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Windows"
  sku_name            = "WS1"
  worker_count        = 1
}

resource "azurerm_service_plan" "north" {
  name                = "north"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  os_type             = "Linux"
  sku_name            = "P1v3"
  worker_count        = 1
}

resource "azurerm_service_plan" "isolated" {
  name                       = "isolated"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  os_type                    = "Linux"
  sku_name                   = "I1v2"
  worker_count               = 2
  app_service_environment_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/hostingEnvironments/shared"
}
