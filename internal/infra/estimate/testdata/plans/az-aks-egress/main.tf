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

# The cluster egresses through addresses of the plan, so AKS makes none.
resource "azurerm_public_ip" "egress" {
  count               = 2
  name                = "egress-${count.index}"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  allocation_method   = "Static"
}

resource "azurerm_kubernetes_cluster" "addresses" {
  name                = "addresses"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  dns_prefix          = "addresses"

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
    load_balancer_profile {
      outbound_ip_address_ids = azurerm_public_ip.egress[*].id
    }
  }
}

resource "azurerm_public_ip_prefix" "egress" {
  name                = "egress"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  prefix_length       = 31
}

resource "azurerm_kubernetes_cluster" "prefix" {
  name                = "prefix"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  dns_prefix          = "prefix"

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
    load_balancer_profile {
      outbound_ip_prefix_ids = [azurerm_public_ip_prefix.egress.id]
    }
  }
}

# AKS makes a NAT gateway for the cluster, and an application gateway for its
# ingress. The plan holds neither.
resource "azurerm_kubernetes_cluster" "gateways" {
  name                = "gateways"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  dns_prefix          = "gateways"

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

  ingress_application_gateway {
    gateway_name = "made"
    subnet_cidr  = "10.225.0.0/16"
  }

  network_profile {
    network_plugin      = "azure"
    network_plugin_mode = "overlay"
    network_data_plane  = "cilium"
    outbound_type       = "managedNATGateway"

    nat_gateway_profile {
      managed_outbound_ip_count = 2
    }

    advanced_networking {
      observability_enabled = true
      security_enabled      = true
    }
  }
}
