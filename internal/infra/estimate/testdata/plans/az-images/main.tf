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

resource "azurerm_managed_disk" "os" {
  resource_group_name  = azurerm_resource_group.main.name
  location             = azurerm_resource_group.main.location
  name                 = "os"
  storage_account_type = "Premium_LRS"
  create_option        = "Empty"
  disk_size_gb         = 128
}

resource "azurerm_image" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-main"

  os_disk {
    os_type         = "Linux"
    os_state        = "Generalized"
    managed_disk_id = azurerm_managed_disk.os.id
    storage_type    = "Premium_LRS"
  }
}

resource "azurerm_image" "zones" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-zones"
  zone_resilient      = true

  os_disk {
    os_type         = "Linux"
    os_state        = "Generalized"
    managed_disk_id = azurerm_managed_disk.os.id
    storage_type    = "Premium_LRS"
  }
}

resource "azurerm_image" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-quiet"

  os_disk {
    os_type         = "Linux"
    os_state        = "Generalized"
    managed_disk_id = azurerm_managed_disk.os.id
    storage_type    = "Premium_LRS"
  }
}

resource "azurerm_shared_image_gallery" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
}

resource "azurerm_shared_image" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example"
  gallery_name        = azurerm_shared_image_gallery.main.name
  os_type             = "Linux"

  identifier {
    publisher = "Example"
    offer     = "Example"
    sku       = "Example"
  }
}

resource "azurerm_shared_image_version" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "1.0.421"
  gallery_name        = azurerm_shared_image_gallery.main.name
  image_name          = azurerm_shared_image.main.name
  managed_image_id    = azurerm_image.main.id

  target_region {
    name                   = "West Europe"
    regional_replica_count = 2
  }

  target_region {
    name                   = "North Europe"
    regional_replica_count = 1
    storage_account_type   = "Standard_ZRS"
  }
}

# Azure names no price for a replica on premium storage.
resource "azurerm_shared_image_version" "premium" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "1.0.767"
  gallery_name        = azurerm_shared_image_gallery.main.name
  image_name          = azurerm_shared_image.main.name
  managed_image_id    = azurerm_image.main.id

  target_region {
    name                   = "West Europe"
    regional_replica_count = 1
    storage_account_type   = "Premium_LRS"
  }

  target_region {
    name                   = "North Europe"
    regional_replica_count = 3
  }
}

resource "azurerm_shared_image_version" "shallow" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "1.0.762"
  gallery_name        = azurerm_shared_image_gallery.main.name
  image_name          = azurerm_shared_image.main.name
  managed_image_id    = azurerm_image.main.id
  replication_mode    = "Shallow"

  target_region {
    name                   = "West Europe"
    regional_replica_count = 1
  }
}

# No usage stated.
resource "azurerm_shared_image_version" "without_use" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "1.0.1216"
  gallery_name        = azurerm_shared_image_gallery.main.name
  image_name          = azurerm_shared_image.main.name
  managed_image_id    = azurerm_image.main.id

  target_region {
    name                   = "West Europe"
    regional_replica_count = 1
  }
}

resource "azurerm_shared_image_version" "replicas_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "1.0.1482"
  gallery_name        = azurerm_shared_image_gallery.main.name
  image_name          = azurerm_shared_image.main.name
  managed_image_id    = azurerm_image.main.id

  target_region {
    name                   = "West Europe"
    regional_replica_count = length(terraform_data.later.output)
  }
}

resource "azurerm_shared_image_version" "type_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "1.0.1081"
  gallery_name        = azurerm_shared_image_gallery.main.name
  image_name          = azurerm_shared_image.main.name
  managed_image_id    = azurerm_image.main.id

  target_region {
    name                   = "West Europe"
    regional_replica_count = 1
    storage_account_type   = terraform_data.later.output
  }
}

resource "azurerm_shared_image_version" "mode_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "1.0.1052"
  gallery_name        = azurerm_shared_image_gallery.main.name
  image_name          = azurerm_shared_image.main.name
  managed_image_id    = azurerm_image.main.id
  replication_mode    = terraform_data.later.output

  target_region {
    name                   = "West Europe"
    regional_replica_count = 1
  }
}
