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

resource "azurerm_kubernetes_cluster" "shared" {
  name                = "shared"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  dns_prefix          = "shared"

  default_node_pool {
    name       = "system"
    vm_size    = "Standard_D2s_v5"
    node_count = 1
  }

  identity {
    type = "SystemAssigned"
  }

  node_provisioning_profile {
    mode = "Manual"
  }
}

# Autoscaled with no usage: priced at min_count.
resource "azurerm_kubernetes_cluster_node_pool" "burst" {
  name                  = "burst"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.shared.id
  vm_size               = "Standard_D4s_v5"
  auto_scaling_enabled  = true
  min_count             = 2
  max_count             = 8
}

resource "azurerm_kubernetes_cluster_node_pool" "spot" {
  name                  = "spot"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.shared.id
  vm_size               = "Standard_D2s_v5"
  priority              = "Spot"
  eviction_policy       = "Delete"
  spot_max_price        = -1
  node_count            = 3
  node_taints           = ["kubernetes.azure.com/scalesetpriority=spot:NoSchedule"]
  node_labels           = { "kubernetes.azure.com/scalesetpriority" = "spot" }
}

# A pool of a cluster the plan does not hold: its location is not known.
resource "azurerm_kubernetes_cluster_node_pool" "orphan" {
  name                  = "orphan"
  kubernetes_cluster_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.ContainerService/managedClusters/elsewhere"
  vm_size               = "Standard_D2s_v5"
  node_count            = 1
}

# Its egress goes through a route of its own, so no load balancer is certain.
resource "azurerm_kubernetes_cluster" "routed" {
  name                = "routed"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  dns_prefix          = "routed"

  default_node_pool {
    name       = "system"
    vm_size    = "Standard_D2s_v5"
    node_count = 1
  }

  identity {
    type = "SystemAssigned"
  }

  node_provisioning_profile {
    mode = "Manual"
  }

  network_profile {
    network_plugin = "azure"
    outbound_type  = "userDefinedRouting"
  }
}

# A Basic load balancer has no price. Its nodes have public IPs of their own,
# and AKS adds more nodes, which the plan does not state.
resource "azurerm_kubernetes_cluster" "basic" {
  name                = "basic"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  dns_prefix          = "basic"

  default_node_pool {
    name       = "system"
    vm_size    = "Standard_D2s_v5"
    node_count = 1

    node_public_ip_enabled = true
  }

  identity {
    type = "SystemAssigned"
  }

  node_provisioning_profile {
    mode = "Auto"
  }

  network_profile {
    network_plugin    = "azure"
    load_balancer_sku = "basic"
  }
}
