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

# Two units, two more in the second region and one in the third.
resource "azurerm_api_management" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "Premium_2"
  additional_location {
    location = "North Europe"
  }
  additional_location {
    location = "Italy North"
    capacity = 1
  }
}

resource "azurerm_api_management_api" "orders" {
  name                = "orders"
  resource_group_name = azurerm_resource_group.main.name
  api_management_name = azurerm_api_management.main.name
  revision            = "1"
  display_name        = "Orders"
  path                = "orders"
  protocols           = ["https"]
}

resource "azurerm_api_management_gateway" "site" {
  name              = "site"
  api_management_id = azurerm_api_management.main.id
  location_data {
    name = "Data centre"
  }
}

# One workspace more than the price includes.
resource "azurerm_api_management_workspace" "team" {
  count             = 6
  name              = "team-${count.index}"
  api_management_id = azurerm_api_management.main.id
  display_name      = "Team ${count.index}"
}

resource "azurerm_api_management_standalone_gateway" "shared" {
  name                = "example-shared"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku {
    name     = "WorkspaceGatewayPremium"
    capacity = 2
  }
}

resource "azurerm_api_management_standalone_gateway" "small" {
  name                = "example-small"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  sku {
    name     = "WorkspaceGatewayPremium"
  }
}

resource "azurerm_api_management" "basic" {
  name                = "example-basic"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "Basic_2"
}

resource "azurerm_api_management" "standard" {
  name                = "example-standard"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "Standard_3"
}

resource "azurerm_api_management" "basic_v2" {
  name                = "example-basic-v2"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "BasicV2_1"
}

resource "azurerm_api_management" "standard_v2" {
  name                = "example-standard-v2"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "StandardV2_2"
}

resource "azurerm_api_management" "premium_v2" {
  name                = "example-premium-v2"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "PremiumV2_3"
}

# Serves no more requests than its price includes.
resource "azurerm_api_management" "standard_v2_quiet" {
  name                = "example-standard-v2-quiet"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "StandardV2_1"
}

resource "azurerm_api_management" "basic_v2_quiet" {
  name                = "example-basic-v2-quiet"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "BasicV2_1"
}

resource "azurerm_api_management" "test" {
  name                = "example-test"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "Developer_1"
}

# Free, as its instance is of the Developer tier.
resource "azurerm_api_management_gateway" "test" {
  name              = "test"
  api_management_id = azurerm_api_management.test.id
  location_data {
    name = "Data centre"
  }
}

resource "azurerm_api_management_workspace" "test" {
  count             = 5
  name              = "test-${count.index}"
  api_management_id = azurerm_api_management.test.id
  display_name      = "Team ${count.index}"
}

resource "azurerm_api_management" "events" {
  name                = "example-events"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  publisher_name      = "Example"
  publisher_email     = "api@example.com"
  sku_name            = "Consumption_0"
}
