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

resource "azurerm_storage_account" "main" {
  name                     = "examplemain"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

resource "azurerm_notification_hub_namespace" "free" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-free"
  namespace_type      = "NotificationHub"
  sku_name            = "Free"
}

resource "azurerm_notification_hub_namespace" "basic" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-basic"
  namespace_type      = "NotificationHub"
  sku_name            = "Basic"
}

resource "azurerm_notification_hub_namespace" "standard" {
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  name                    = "example-standard"
  namespace_type          = "NotificationHub"
  sku_name                = "Standard"
  zone_redundancy_enabled = true
}

# No usage stated.
resource "azurerm_notification_hub_namespace" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-quiet"
  namespace_type      = "NotificationHub"
  sku_name            = "Standard"
}

resource "azurerm_notification_hub_namespace" "tier_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-tier_later"
  namespace_type      = "NotificationHub"
  sku_name            = terraform_data.later.output
}

resource "azurerm_notification_hub_namespace" "zones_later" {
  resource_group_name     = azurerm_resource_group.main.name
  location                = azurerm_resource_group.main.location
  name                    = "example-zones_later"
  namespace_type          = "NotificationHub"
  sku_name                = "Free"
  zone_redundancy_enabled = terraform_data.later.output == "x"
}

resource "azurerm_notification_hub" "main" {
  name                = "main"
  namespace_name      = azurerm_notification_hub_namespace.basic.name
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
}

resource "azurerm_eventgrid_namespace" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-main"
  capacity            = 2

  topic_spaces_configuration {}
}

# One throughput unit, no MQTT, no usage stated.
resource "azurerm_eventgrid_namespace" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-quiet"
}

resource "azurerm_eventgrid_namespace" "capacity_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-later"
  capacity            = length(terraform_data.later.output)

  topic_spaces_configuration {}
}

resource "azurerm_eventgrid_topic" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
}

# No usage stated.
resource "azurerm_eventgrid_topic" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-quiet"
}

resource "azurerm_eventgrid_domain" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
}

# No usage stated.
resource "azurerm_eventgrid_domain" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-quiet"
}

resource "azurerm_eventgrid_system_topic" "account" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "account"
  source_resource_id  = azurerm_storage_account.main.id
  topic_type          = "Microsoft.Storage.StorageAccounts"
}

# No usage stated.
resource "azurerm_eventgrid_system_topic" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "quiet"
  source_resource_id  = azurerm_key_vault.main.id
  topic_type          = "Microsoft.KeyVault.vaults"
}

# The events of a resource group have no region.
resource "azurerm_eventgrid_system_topic" "group" {
  name                = "group"
  resource_group_name = azurerm_resource_group.main.name
  location            = "Global"
  source_resource_id  = azurerm_resource_group.main.id
  topic_type          = "Microsoft.Resources.ResourceGroups"
}

# Priced on their topic and domain.
resource "azurerm_eventgrid_event_subscription" "topic" {
  name  = "topic"
  scope = azurerm_eventgrid_topic.main.id

  storage_queue_endpoint {
    storage_account_id = azurerm_storage_account.main.id
    queue_name         = "events"
  }
}

resource "azurerm_eventgrid_event_subscription" "domain" {
  name  = "domain"
  scope = azurerm_eventgrid_domain.main.id

  storage_queue_endpoint {
    storage_account_id = azurerm_storage_account.main.id
    queue_name         = "events"
  }
}

resource "azurerm_eventgrid_event_subscription" "system" {
  name  = "system"
  scope = azurerm_eventgrid_system_topic.group.id

  storage_queue_endpoint {
    storage_account_id = azurerm_storage_account.main.id
    queue_name         = "events"
  }
}

# Azure makes a system topic for it.
resource "azurerm_eventgrid_event_subscription" "account" {
  name  = "account"
  scope = azurerm_storage_account.main.id

  storage_queue_endpoint {
    storage_account_id = azurerm_storage_account.main.id
    queue_name         = "events"
  }
}

resource "azurerm_eventgrid_event_subscription" "account_quiet" {
  name  = "account-quiet"
  scope = azurerm_storage_account.main.id

  storage_queue_endpoint {
    storage_account_id = azurerm_storage_account.main.id
    queue_name         = "events"
  }
}

resource "azurerm_eventgrid_event_subscription" "vault" {
  name  = "vault"
  scope = azurerm_key_vault.main.id

  storage_queue_endpoint {
    storage_account_id = azurerm_storage_account.main.id
    queue_name         = "events"
  }
}

resource "azurerm_eventgrid_event_subscription" "registry" {
  name  = "registry"
  scope = azurerm_container_registry.main.id

  storage_queue_endpoint {
    storage_account_id = azurerm_storage_account.main.id
    queue_name         = "events"
  }
}

resource "azurerm_eventgrid_event_subscription" "hub" {
  name  = "hub"
  scope = azurerm_iothub.main.id

  storage_queue_endpoint {
    storage_account_id = azurerm_storage_account.main.id
    queue_name         = "events"
  }
}

resource "azurerm_eventgrid_event_subscription" "group" {
  name  = "group"
  scope = azurerm_resource_group.main.id

  storage_queue_endpoint {
    storage_account_id = azurerm_storage_account.main.id
    queue_name         = "events"
  }
}

# Another source: its region is not read.
resource "azurerm_eventgrid_event_subscription" "elsewhere" {
  name  = "elsewhere"
  scope = azurerm_signalr_service.main.id

  storage_queue_endpoint {
    storage_account_id = azurerm_storage_account.main.id
    queue_name         = "events"
  }
}

resource "azurerm_key_vault" "main" {
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  name                       = "example"
  tenant_id                  = "00000000-0000-0000-0000-000000000000"
  sku_name                   = "standard"
  rbac_authorization_enabled = true
}

resource "azurerm_container_registry" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "exampleregistry"
  sku                 = "Basic"
}

resource "azurerm_iothub" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"

  sku {
    name     = "F1"
    capacity = 1
  }
}

resource "azurerm_signalr_service" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"

  sku {
    name     = "Free_F1"
    capacity = 1
  }
}
