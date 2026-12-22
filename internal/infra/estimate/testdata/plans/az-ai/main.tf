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

resource "azurerm_cognitive_account" "models" {
  name                = "models"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  kind                = "OpenAI"
  sku_name            = "S0"
}

resource "azurerm_cognitive_account" "speech" {
  name                = "speech"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  kind                = "SpeechServices"
  sku_name            = "S0"
}

resource "azurerm_cognitive_account" "trial" {
  name                = "trial"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  kind                = "TextTranslation"
  sku_name            = "F0"
}

resource "azurerm_cognitive_account" "unused" {
  name                = "unused"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  kind                = "AIServices"
  sku_name            = "S0"
}

# Fifty units of throughput bought by the hour.
resource "azurerm_cognitive_deployment" "bought" {
  name                 = "bought"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format  = "OpenAI"
    name    = "gpt-4.1"
    version = "2025-04-14"
  }

  sku {
    name     = "GlobalProvisionedManaged"
    capacity = 50
  }
}

resource "azurerm_cognitive_deployment" "regional" {
  name                 = "regional"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format = "OpenAI"
    name   = "gpt-5-mini"
  }

  sku {
    name     = "ProvisionedManaged"
    capacity = 25
  }
}

resource "azurerm_cognitive_deployment" "unstated" {
  name                 = "unstated"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format  = "OpenAI"
    name    = "gpt-4.1"
    version = "2025-04-14"
  }

  sku {
    name = "GlobalProvisionedManaged"
  }
}

resource "azurerm_cognitive_deployment" "zone" {
  name                 = "zone"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format  = "OpenAI"
    name    = "gpt-4o"
    version = "2024-11-20"
  }

  sku {
    name     = "DataZoneProvisionedManaged"
    capacity = 15
  }
}

resource "azurerm_cognitive_deployment" "chat" {
  name                 = "chat"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format  = "OpenAI"
    name    = "gpt-4o"
    version = "2024-11-20"
  }

  sku {
    name     = "GlobalStandard"
    capacity = 30
  }
}

resource "azurerm_cognitive_deployment" "large" {
  name                 = "large"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format  = "OpenAI"
    name    = "gpt-5"
    version = "2025-08-07"
  }

  sku {
    name     = "DataZoneStandard"
    capacity = 100
  }
}

resource "azurerm_cognitive_deployment" "newest" {
  name                 = "newest"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format = "OpenAI"
    name   = "gpt-6-sol"
  }

  sku {
    name     = "GlobalStandard"
    capacity = 100
  }
}

resource "azurerm_cognitive_deployment" "search" {
  name                 = "search"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format  = "OpenAI"
    name    = "text-embedding-3-large"
    version = "1"
  }

  sku {
    name     = "GlobalStandard"
    capacity = 120
  }
}

# No usage stated.
resource "azurerm_cognitive_deployment" "silent" {
  name                 = "silent"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format  = "OpenAI"
    name    = "gpt-4.1"
    version = "2025-04-14"
  }

  sku {
    name     = "GlobalStandard"
    capacity = 10
  }
}

# A version, a model and a maker this release holds no price of.
resource "azurerm_cognitive_deployment" "older" {
  name                 = "older"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format  = "OpenAI"
    name    = "gpt-4o"
    version = "2024-05-13"
  }

  sku {
    name     = "GlobalStandard"
    capacity = 10
  }
}

resource "azurerm_cognitive_deployment" "picture" {
  name                 = "picture"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format  = "OpenAI"
    name    = "dall-e-3"
    version = "3.0"
  }

  sku {
    name     = "Standard"
    capacity = 1
  }
}

resource "azurerm_cognitive_deployment" "other" {
  name                 = "other"
  cognitive_account_id = azurerm_cognitive_account.models.id

  model {
    format  = "xAI"
    name    = "grok-4"
    version = "1"
  }

  sku {
    name     = "GlobalProvisionedManaged"
    capacity = 15
  }
}
