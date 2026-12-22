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

resource "azurerm_virtual_network" "seed" {
  name                = "seed"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  address_space       = ["10.0.0.0/16"]
}

# Replicas on a serverless GPU are not priced.
resource "azurerm_container_app_environment" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  workload_profile {
    name                  = "Consumption"
    workload_profile_type = "Consumption"
  }
  workload_profile {
    name                  = "gpu"
    workload_profile_type = "Consumption-GPU-NC8as-T4"
  }
}

# The minimum is known after apply.
resource "azurerm_container_app" "later" {
  name                         = "later"
  resource_group_name          = azurerm_resource_group.main.name
  container_app_environment_id = azurerm_container_app_environment.main.id
  revision_mode                = "Single"
  template {
    min_replicas = length(azurerm_virtual_network.seed.id) > 0 ? 2 : 1
    container {
      name   = "later"
      image  = "example.azurecr.io/later:1"
      cpu    = 0.5
      memory = "1Gi"
    }
  }
  ingress {
    external_enabled = true
    target_port      = 8080
    traffic_weight {
      latest_revision = true
      percentage      = 100
    }
  }
}

# Several revisions can be active, each with a minimum of its own.
resource "azurerm_container_app" "versions" {
  name                         = "versions"
  resource_group_name          = azurerm_resource_group.main.name
  container_app_environment_id = azurerm_container_app_environment.main.id
  revision_mode                = "Multiple"
  template {
    min_replicas = 1
    container {
      name   = "versions"
      image  = "example.azurecr.io/versions:1"
      cpu    = 0.5
      memory = "1Gi"
    }
  }
  ingress {
    external_enabled = true
    target_port      = 8080
    traffic_weight {
      latest_revision = true
      percentage      = 100
    }
  }
}

resource "azurerm_container_app" "model" {
  name                         = "model"
  resource_group_name          = azurerm_resource_group.main.name
  container_app_environment_id = azurerm_container_app_environment.main.id
  revision_mode                = "Single"
  workload_profile_name        = "gpu"
  template {
    min_replicas = 1
    container {
      name   = "model"
      image  = "example.azurecr.io/model:1"
      cpu    = 8
      memory = "56Gi"
    }
  }
  ingress {
    external_enabled = true
    target_port      = 8080
    traffic_weight {
      latest_revision = true
      percentage      = 100
    }
  }
}

# The size of the profile is known after apply.
resource "azurerm_container_app_environment" "sized_later" {
  name                = "example-sized-later"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  workload_profile {
    name                  = "general"
    workload_profile_type = length(azurerm_virtual_network.seed.id) > 0 ? "D4" : "D8"
    minimum_count         = 1
    maximum_count         = 3
  }
}

# The minimum of the profile is known after apply.
resource "azurerm_container_app_environment" "counted_later" {
  name                = "example-counted-later"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  workload_profile {
    name                  = "general"
    workload_profile_type = "D4"
    minimum_count         = length(azurerm_virtual_network.seed.id) > 0 ? 2 : 1
    maximum_count         = 3
  }
}

# The GPUs of a dedicated profile are not priced.
resource "azurerm_container_app_environment" "gpus" {
  name                = "example-gpus"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  workload_profile {
    name                  = "gpu"
    workload_profile_type = "NC24-A100"
    minimum_count         = 1
    maximum_count         = 1
  }
}

# The region is known after apply.
resource "azurerm_container_app_environment" "placed_later" {
  name                = "example-placed-later"
  resource_group_name = azurerm_resource_group.main.name
  location            = length(azurerm_virtual_network.seed.id) > 0 ? "North Europe" : "West Europe"
  workload_profile {
    name                  = "general"
    workload_profile_type = "D4"
    minimum_count         = 1
    maximum_count         = 3
  }
}

resource "azurerm_container_app" "placed_later" {
  name                         = "placed-later"
  resource_group_name          = azurerm_resource_group.main.name
  container_app_environment_id = azurerm_container_app_environment.placed_later.id
  revision_mode                = "Single"
  template {
    min_replicas = 1
    container {
      name   = "api"
      image  = "example.azurecr.io/api:1"
      cpu    = 0.5
      memory = "1Gi"
    }
  }
}
