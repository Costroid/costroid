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

resource "terraform_data" "input" {
  input = { place = "westeurope", tier = "Standard", units = 2, capture = true }
}

resource "azurerm_eventhub_namespace" "captured_later" {
  name                = "costroid-example-captured-later"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard"
}

resource "azurerm_eventhub" "captured_later" {
  name              = "captured_later"
  namespace_id      = azurerm_eventhub_namespace.captured_later.id
  partition_count   = 4
  message_retention = 1

  capture_description {
    enabled  = terraform_data.input.output.capture
    encoding = "Avro"

    destination {
      name                = "EventHubArchive.AzureBlockBlob"
      archive_name_format = "{Namespace}/{EventHub}/{PartitionId}/{Year}/{Month}/{Day}/{Hour}/{Minute}/{Second}"
      blob_container_name = "events"
      storage_account_id  = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Storage/storageAccounts/costroidexample"
    }
  }
}

resource "azurerm_eventhub_namespace" "placeless" {
  name                = "costroid-example-placeless"
  location            = terraform_data.input.output.place
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard"
}

resource "azurerm_eventhub_namespace" "tierless" {
  name                = "costroid-example-tierless"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = terraform_data.input.output.tier
}

resource "azurerm_eventhub_namespace" "unsized" {
  name                = "costroid-example-unsized"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku                 = "Standard"
  capacity            = terraform_data.input.output.units
}

resource "azurerm_eventhub_cluster" "later" {
  name                = "later"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  sku_name            = terraform_data.input.output.tier
}
