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

resource "azurerm_signalr_service" "chat" {
  name                = "chat-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = "Standard_S1"
    capacity = 2
  }
}

# It scales by itself, and nothing says how many units it runs.
resource "azurerm_signalr_service" "scaled" {
  name                = "scaled"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = "Premium_P1"
    capacity = 5
  }
}

resource "azurerm_monitor_autoscale_setting" "scaled" {
  name                = "scaled"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_signalr_service.scaled.id

  profile {
    name = "default"

    capacity {
      default = 5
      minimum = 3
      maximum = 10
    }
  }
}

resource "azurerm_signalr_service" "free" {
  name                = "free-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = "Free_F1"
    capacity = 1
  }
}

resource "azurerm_web_pubsub" "feed" {
  name                = "feed-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Premium_P2"
  capacity            = 100
}

# The provider sets one unit.
resource "azurerm_web_pubsub" "small" {
  name                = "small"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Standard_S1"
}

resource "azurerm_web_pubsub" "free" {
  name                = "nothing"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Free_F1"
}

resource "azurerm_web_pubsub_hub" "news" {
  name          = "news"
  web_pubsub_id = azurerm_web_pubsub.feed.id
}

# It scales by itself. The usage file says how many units it runs.
resource "azurerm_web_pubsub" "scaled" {
  name                = "wide-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Premium_P1"
  capacity            = 4
}

resource "azurerm_monitor_autoscale_setting" "wide" {
  name                = "wide-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_web_pubsub.scaled.id

  profile {
    name = "default"

    capacity {
      default = 4
      minimum = 2
      maximum = 10
    }
  }
}

resource "azurerm_web_pubsub_socketio" "game" {
  name                = "game-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = "Standard_S1"
    capacity = 3
  }
}

resource "azurerm_monitor_autoscale_setting" "race" {
  name                = "race-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  target_resource_id  = azurerm_web_pubsub_socketio.race.id

  profile {
    name = "default"

    capacity {
      default = 6
      minimum = 5
      maximum = 10
    }
  }
}

resource "azurerm_web_pubsub_socketio" "race" {
  name                = "race-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name     = "Premium_P1"
    capacity = 6
  }
}

resource "azurerm_web_pubsub_socketio" "free" {
  name                = "idle-app"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location

  sku {
    name = "Free_F1"
  }
}
