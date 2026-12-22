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

# A value the plan does not know until apply.
resource "terraform_data" "later" {
  input = "x"
}

resource "azurerm_netapp_account" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
}

resource "azurerm_netapp_pool" "standard" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "standard"
  account_name        = azurerm_netapp_account.main.name
  service_level       = "Standard"
  size_in_tb          = 4
}

resource "azurerm_netapp_pool" "double" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "double"
  account_name        = azurerm_netapp_account.main.name
  service_level       = "Ultra"
  size_in_tb          = 2
  encryption_type     = "Double"
}

# Pays for the one MiB/s past the first 128.
resource "azurerm_netapp_pool" "flexible" {
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  name                    = "flexible"
  account_name            = azurerm_netapp_account.main.name
  service_level           = "Flexible"
  size_in_tb              = 1
  qos_type                = "Manual"
  custom_throughput_mibps = 129
}

# The first 128 MiB/s are part of its price.
resource "azurerm_netapp_pool" "baseline" {
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  name                    = "baseline"
  account_name            = azurerm_netapp_account.main.name
  service_level           = "Flexible"
  size_in_tb              = 1
  qos_type                = "Manual"
  custom_throughput_mibps = 128
}

# 1,500 GiB of its 4 TiB are cool.
resource "azurerm_netapp_pool" "cool" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "cool"
  account_name        = azurerm_netapp_account.main.name
  service_level       = "Premium"
  size_in_tb          = 4
  cool_access_enabled = true
}

# Does not say how much is cool.
resource "azurerm_netapp_pool" "cool_quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "cool_quiet"
  account_name        = azurerm_netapp_account.main.name
  service_level       = "Standard"
  size_in_tb          = 4
  cool_access_enabled = true
}

# Azure states no price for it.
resource "azurerm_netapp_pool" "flexible_double" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "flexible_double"
  account_name        = azurerm_netapp_account.main.name
  service_level       = "Flexible"
  size_in_tb          = 1
  encryption_type     = "Double"
}

# Sizes and levels the plan does not know until apply.
resource "azurerm_netapp_pool" "size_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "size_later"
  account_name        = azurerm_netapp_account.main.name
  service_level       = "Standard"
  size_in_tb          = length(terraform_data.later.output) + 4
}

resource "azurerm_netapp_pool" "level_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "level_later"
  account_name        = azurerm_netapp_account.main.name
  service_level       = terraform_data.later.output
  size_in_tb          = 4
}

resource "azurerm_netapp_pool" "encryption_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "encryption_later"
  account_name        = azurerm_netapp_account.main.name
  service_level       = "Premium"
  size_in_tb          = 4
  encryption_type     = terraform_data.later.output
}

resource "azurerm_netapp_pool" "cool_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "cool_later"
  account_name        = azurerm_netapp_account.main.name
  service_level       = "Standard"
  size_in_tb          = 4
  cool_access_enabled = terraform_data.later.output == "x"
}

resource "azurerm_netapp_pool" "throughput_later" {
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  name                    = "throughput_later"
  account_name            = azurerm_netapp_account.main.name
  service_level           = "Flexible"
  size_in_tb              = 1
  qos_type                = "Manual"
  custom_throughput_mibps = length(terraform_data.later.output) + 200
}

resource "azurerm_elastic_san" "main" {
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  name                 = "example-main"
  base_size_in_tib     = 1
  extended_size_in_tib = 1

  sku {
    name = "Premium_LRS"
  }
}

resource "azurerm_elastic_san" "zones" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-zones"
  base_size_in_tib    = 3

  sku {
    name = "Premium_ZRS"
  }
}

resource "azurerm_elastic_san" "sku_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-sku_later"
  base_size_in_tib    = 1

  sku {
    name = terraform_data.later.output
  }
}

resource "azurerm_elastic_san" "extended_later" {
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  name                 = "example-extended_later"
  base_size_in_tib     = 1
  extended_size_in_tib = length(terraform_data.later.output)

  sku {
    name = "Premium_LRS"
  }
}

resource "azurerm_elastic_san_volume_group" "main" {
  name           = "main"
  elastic_san_id = azurerm_elastic_san.main.id
}
