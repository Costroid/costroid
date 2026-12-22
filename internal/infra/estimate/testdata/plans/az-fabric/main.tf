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

resource "azurerm_analysis_services_server" "developer" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "exampledeveloper"
  sku                 = "D1"
}

resource "azurerm_analysis_services_server" "basic" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "examplebasic"
  sku                 = "B1"
}

resource "azurerm_analysis_services_server" "standard" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "examplestandard"
  sku                 = "S1"
}

resource "azurerm_analysis_services_server" "v2" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "examplev2"
  sku                 = "S8v2"
}

# Runs in the working hours alone.
resource "azurerm_analysis_services_server" "paused" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "examplepaused"
  sku                 = "S1"
}

resource "azurerm_analysis_services_server" "sku_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "exampleskulater"
  sku                 = terraform_data.later.output
}

resource "azurerm_fabric_capacity" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "examplemain"

  sku {
    name = "F8"
    tier = "Fabric"
  }
}

# Runs in the working hours alone.
resource "azurerm_fabric_capacity" "paused" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "examplepaused"

  sku {
    name = "F2"
    tier = "Fabric"
  }
}

resource "azurerm_fabric_capacity" "sku_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "exampleskulater"

  sku {
    name = terraform_data.later.output
    tier = "Fabric"
  }
}

resource "azurerm_key_vault_managed_hardware_security_module" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
  sku_name            = "Standard_B1"
  tenant_id           = "00000000-0000-0000-0000-000000000000"
  admin_object_ids    = ["00000000-0000-0000-0000-000000000000"]
}
