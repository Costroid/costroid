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

# One dedicated profile, whose instances past the minimum the usage file states.
resource "azurerm_container_app_environment" "main" {
  name                = "example-main"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  workload_profile {
    name                  = "Consumption"
    workload_profile_type = "Consumption"
  }
  workload_profile {
    name                  = "general"
    workload_profile_type = "D4"
    minimum_count         = 2
    maximum_count         = 5
  }
}

resource "azurerm_container_app" "api" {
  name                         = "api"
  resource_group_name          = azurerm_resource_group.main.name
  container_app_environment_id = azurerm_container_app_environment.main.id
  revision_mode                = "Single"
  template {
    min_replicas = 2
    container {
      name   = "api"
      image  = "example.azurecr.io/api:1"
      cpu    = 0.75
      memory = "1.5Gi"
    }
    container {
      name   = "proxy"
      image  = "example.azurecr.io/proxy:1"
      cpu    = 0.25
      memory = "0.5Gi"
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

# Reached from inside the environment alone, so its requests are not charged.
resource "azurerm_container_app" "orders" {
  name                         = "orders"
  resource_group_name          = azurerm_resource_group.main.name
  container_app_environment_id = azurerm_container_app_environment.main.id
  revision_mode                = "Single"
  template {
    min_replicas = 1
    container {
      name   = "orders"
      image  = "example.azurecr.io/orders:1"
      cpu    = 0.5
      memory = "1Gi"
    }
  }
  ingress {
    external_enabled = false
    target_port      = 8080
    traffic_weight {
      latest_revision = true
      percentage      = 100
    }
  }
}

# Scales to zero, whatever its revisions.
resource "azurerm_container_app" "mail" {
  name                         = "mail"
  resource_group_name          = azurerm_resource_group.main.name
  container_app_environment_id = azurerm_container_app_environment.main.id
  revision_mode                = "Multiple"
  template {
    container {
      name   = "mail"
      image  = "example.azurecr.io/mail:1"
      cpu    = 0.25
      memory = "0.5Gi"
    }
  }
}

# Runs on the instances of the dedicated profile.
resource "azurerm_container_app" "search" {
  name                         = "search"
  resource_group_name          = azurerm_resource_group.main.name
  container_app_environment_id = azurerm_container_app_environment.main.id
  revision_mode                = "Single"
  workload_profile_name        = "general"
  template {
    min_replicas = 2
    container {
      name   = "search"
      image  = "example.azurecr.io/search:1"
      cpu    = 2
      memory = "8Gi"
    }
  }
}

resource "azurerm_container_app_job" "nightly" {
  name                         = "nightly"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  container_app_environment_id = azurerm_container_app_environment.main.id
  replica_timeout_in_seconds   = 1800
  schedule_trigger_config {
    cron_expression = "0 2 * * *"
  }
  template {
    container {
      name   = "nightly"
      image  = "example.azurecr.io/nightly:1"
      cpu    = 1
      memory = "2Gi"
    }
  }
}

resource "azurerm_container_app_job" "index" {
  name                         = "index"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  container_app_environment_id = azurerm_container_app_environment.main.id
  replica_timeout_in_seconds   = 1800
  workload_profile_name        = "general"
  schedule_trigger_config {
    cron_expression = "0 2 * * *"
  }
  template {
    container {
      name   = "index"
      image  = "example.azurecr.io/index:1"
      cpu    = 2
      memory = "8Gi"
    }
  }
}

# Two dedicated profiles, and a private endpoint, which adds a charge of its own.
resource "azurerm_container_app_environment" "private" {
  name                = "example-private"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  workload_profile {
    name                  = "general"
    workload_profile_type = "D8"
    minimum_count         = 1
    maximum_count         = 3
  }
  workload_profile {
    name                  = "memory"
    workload_profile_type = "E4"
    minimum_count         = 0
    maximum_count         = 2
  }
}

# One instance of each other size.
resource "azurerm_container_app_environment" "sizes" {
  name                = "example-sizes"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  workload_profile {
    name                  = "d8"
    workload_profile_type = "D8"
    minimum_count         = 1
    maximum_count         = 1
  }
  workload_profile {
    name                  = "d16"
    workload_profile_type = "D16"
    minimum_count         = 1
    maximum_count         = 1
  }
  workload_profile {
    name                  = "d32"
    workload_profile_type = "D32"
    minimum_count         = 1
    maximum_count         = 1
  }
  workload_profile {
    name                  = "e4"
    workload_profile_type = "E4"
    minimum_count         = 1
    maximum_count         = 1
  }
  workload_profile {
    name                  = "e8"
    workload_profile_type = "E8"
    minimum_count         = 1
    maximum_count         = 1
  }
  workload_profile {
    name                  = "e16"
    workload_profile_type = "E16"
    minimum_count         = 1
    maximum_count         = 1
  }
  workload_profile {
    name                  = "e32"
    workload_profile_type = "E32"
    minimum_count         = 1
    maximum_count         = 1
  }
}

# No dedicated profile, and a private endpoint.
resource "azurerm_container_app_environment" "open" {
  name                = "example-open"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
}

resource "azurerm_private_endpoint" "private" {
  name                = "private"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  subnet_id           = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/main"
  private_service_connection {
    name                           = "private"
    private_connection_resource_id = azurerm_container_app_environment.private.id
    subresource_names              = ["managedEnvironments"]
    is_manual_connection           = false
  }
}

resource "azurerm_private_endpoint" "open" {
  name                = "open"
  resource_group_name = azurerm_resource_group.main.name
  location            = "North Europe"
  subnet_id           = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/main/subnets/main"
  private_service_connection {
    name                           = "open"
    private_connection_resource_id = azurerm_container_app_environment.open.id
    subresource_names              = ["managedEnvironments"]
    is_manual_connection           = false
  }
}

resource "azurerm_container_app_custom_domain" "api" {
  name             = "api.example.com"
  container_app_id = azurerm_container_app.api.id
  lifecycle {
    ignore_changes = [certificate_binding_type, container_app_environment_certificate_id]
  }
}
