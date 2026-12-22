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

resource "azurerm_kusto_cluster" "main" {
  name                = "examplemain"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = "Standard_E8ads_v5"
    capacity = 3
  }
}

# Its cache is on Premium SSD disks.
resource "azurerm_kusto_cluster" "cache" {
  name                = "examplecache"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = "Standard_E8as_v5+1TB_PS"
    capacity = 2
  }
}

# One VM, with no markup.
resource "azurerm_kusto_cluster" "dev" {
  name                = "exampledev"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = "Dev(No SLA)_Standard_E2a_v4"
    capacity = 1
  }
}

resource "azurerm_kusto_cluster" "devsize" {
  name                = "exampledevsize"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name = "Dev(No SLA)_Standard_E2a_v4"
  }
}

resource "azurerm_kusto_cluster" "scaled" {
  name                = "examplescaled"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name = "Standard_E8ads_v5"
  }

  optimized_auto_scale {
    minimum_instances = 4
    maximum_instances = 10
  }
}

resource "azurerm_kusto_cluster" "stopped" {
  name                = "examplestopped"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name = "Standard_E8ads_v5"
  }
}

resource "terraform_data" "later" {
  input = "x"
}

resource "azurerm_kusto_cluster" "later" {
  name                = "examplelater"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = terraform_data.later.output
    capacity = 3
  }
}
