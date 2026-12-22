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

resource "azurerm_databricks_workspace" "premium" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-premium"
  sku                 = "premium"
}

resource "azurerm_databricks_workspace" "standard" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-standard"
  sku                 = "standard"
}

resource "azurerm_databricks_workspace" "trial" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-trial"
  sku                 = "trial"
}

# No usage stated.
resource "azurerm_databricks_workspace" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-quiet"
  sku                 = "premium"
}

resource "azurerm_databricks_workspace" "secure" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-secure"
  sku                 = "premium"

  enhanced_security_compliance {
    enhanced_security_monitoring_enabled = true
  }
}

resource "azurerm_databricks_workspace" "sku_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-sku_later"
  sku                 = terraform_data.later.output
}

resource "azurerm_powerbi_embedded" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "examplemain"
  sku_name            = "A1"
  administrators      = ["admin@example.com"]
}

# Paused at night and at weekends.
resource "azurerm_powerbi_embedded" "paused" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "examplepaused"
  sku_name            = "A2"
  administrators      = ["admin@example.com"]
}

resource "azurerm_powerbi_embedded" "sku_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "exampleskulater"
  sku_name            = terraform_data.later.output
  administrators      = ["admin@example.com"]
}
