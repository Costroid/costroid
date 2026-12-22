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

resource "azurerm_kubernetes_cluster" "prod" {
  name                = "prod"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  dns_prefix          = "prod"
  sku_tier            = "Standard"

  default_node_pool {
    name                 = "system"
    vm_size              = "Standard_D4s_v5"
    auto_scaling_enabled = true
    min_count            = 2
    max_count            = 6
  }

  identity {
    type = "SystemAssigned"
  }

  node_provisioning_profile {
    mode = "Manual"
  }

  # Two managed public IPs for egress, each billed by the hour.
  network_profile {
    network_plugin = "azure"
    load_balancer_profile {
      managed_outbound_ip_count = 2
    }
  }
}

resource "azurerm_kubernetes_cluster_node_pool" "windows" {
  name                  = "win"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.prod.id
  vm_size               = "Standard_D4s_v5"
  node_count            = 2
  os_type               = "Windows"

  node_public_ip_enabled = true
}

resource "azurerm_kubernetes_cluster_node_pool" "memory" {
  name                  = "memory"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.prod.id
  vm_size               = "Standard_E4s_v5"
  auto_scaling_enabled  = true
  min_count             = 1
  max_count             = 10
  # 300 GiB rounds up to a P20 of 512 GiB.
  os_disk_size_gb = 300
}

# An ephemeral OS disk is on the node's own storage, which D4ds v5 has.
resource "azurerm_kubernetes_cluster_node_pool" "local" {
  name                  = "local"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.prod.id
  vm_size               = "Standard_D4ds_v5"
  node_count            = 1
  os_disk_type          = "Ephemeral"
}

# D4 v5 cannot use Premium SSD, so its managed OS disk is named.
resource "azurerm_kubernetes_cluster_node_pool" "plain" {
  name                  = "plain"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.prod.id
  vm_size               = "Standard_D4_v5"
  node_count            = 1
}

# Premium runs Long Term Support; its price is named and not counted. Its
# pool scales and no usage is given, so it is priced at min_count.
resource "azurerm_kubernetes_cluster" "lts" {
  name                = "lts"
  location            = "North Europe"
  resource_group_name = azurerm_resource_group.main.name
  dns_prefix          = "lts"
  sku_tier            = "Premium"
  support_plan        = "AKSLongTermSupport"

  default_node_pool {
    name                 = "system"
    vm_size              = "Standard_D2s_v5"
    auto_scaling_enabled = true
    min_count            = 2
    max_count            = 5
  }

  identity {
    type = "SystemAssigned"
  }

  node_provisioning_profile {
    mode = "Manual"
  }
}
