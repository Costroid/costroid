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

# Two states its data, the other has none.
resource "azurerm_express_route_circuit" "office" {
  name                  = "office"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = "Amsterdam"
  bandwidth_in_mbps     = 50

  sku {
    tier   = "Standard"
    family = "MeteredData"
  }
}

resource "azurerm_express_route_circuit" "quiet" {
  name                  = "quiet"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = "Frankfurt"
  bandwidth_in_mbps     = 50

  sku {
    tier   = "Standard"
    family = "MeteredData"
  }
}

# The unlimited plan holds the data.
resource "azurerm_express_route_circuit" "world" {
  name                  = "world"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = "Silicon Valley"
  bandwidth_in_mbps     = 1000

  sku {
    tier   = "Premium"
    family = "UnlimitedData"
  }
}

resource "azurerm_express_route_circuit" "near" {
  name                  = "near"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = "Dublin Metro"
  bandwidth_in_mbps     = 2000

  sku {
    tier   = "Local"
    family = "UnlimitedData"
  }
}

# Dubai is in zone 3, where a circuit costs more.
resource "azurerm_express_route_circuit" "dubai" {
  name                  = "dubai"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = "Dubai"
  bandwidth_in_mbps     = 500

  sku {
    tier   = "Premium"
    family = "MeteredData"
  }
}

# Microsoft's list does not name the place: the usage file states its zone.
resource "azurerm_express_route_circuit" "elsewhere" {
  name                  = "elsewhere"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = "Example City"
  bandwidth_in_mbps     = 500

  sku {
    tier   = "Premium"
    family = "MeteredData"
  }
}

resource "azurerm_express_route_circuit" "nowhere" {
  name                  = "nowhere"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  service_provider_name = "Equinix"
  peering_location      = "Example City"
  bandwidth_in_mbps     = 50

  sku {
    tier   = "Standard"
    family = "UnlimitedData"
  }
}

# On a port of ExpressRoute Direct.
resource "azurerm_express_route_circuit" "included" {
  name                  = "included"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  express_route_port_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/expressRoutePorts/main"
  bandwidth_in_gbps     = 10

  sku {
    tier   = "Standard"
    family = "MeteredData"
  }
}

resource "azurerm_express_route_circuit" "premium" {
  name                  = "premium"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  express_route_port_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/expressRoutePorts/main"
  bandwidth_in_gbps     = 5

  sku {
    tier   = "Premium"
    family = "MeteredData"
  }
}

resource "azurerm_express_route_circuit" "local" {
  name                  = "local"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  express_route_port_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/expressRoutePorts/main"
  bandwidth_in_gbps     = 10

  sku {
    tier   = "Local"
    family = "MeteredData"
  }
}

# A Premium one, and no zone in the usage file.
resource "azurerm_express_route_circuit" "unplaced" {
  name                  = "unplaced"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  express_route_port_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/expressRoutePorts/main"
  bandwidth_in_gbps     = 5

  sku {
    tier   = "Premium"
    family = "UnlimitedData"
  }
}

# The data of a metered one has a price by the zone.
resource "azurerm_express_route_circuit" "metered" {
  name                  = "metered"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  express_route_port_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/expressRoutePorts/main"
  bandwidth_in_gbps     = 5

  sku {
    tier   = "Standard"
    family = "MeteredData"
  }
}

# Its port is on the unlimited plan, whose fee holds the data.
resource "azurerm_express_route_circuit" "carried" {
  name                  = "carried"
  location              = azurerm_resource_group.main.location
  resource_group_name   = azurerm_resource_group.main.name
  express_route_port_id = azurerm_express_route_port.unlimited.id
  bandwidth_in_gbps     = 5

  sku {
    tier   = "Standard"
    family = "MeteredData"
  }
}

resource "azurerm_express_route_port" "main" {
  name                = "main"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  peering_location    = "Equinix-Seattle-SE2"
  bandwidth_in_gbps   = 10
  encapsulation       = "Dot1Q"
}

resource "azurerm_express_route_port" "metro" {
  name                = "metro"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  peering_location    = "Amsterdam Metro"
  bandwidth_in_gbps   = 10
  encapsulation       = "Dot1Q"
}

resource "azurerm_express_route_port" "unlimited" {
  name                = "unlimited"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  peering_location    = "Equinix-Dubai-DX1"
  bandwidth_in_gbps   = 100
  encapsulation       = "Dot1Q"
  billing_type        = "UnlimitedData"
}

resource "azurerm_express_route_port" "unplaced" {
  name                = "unplaced"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  peering_location    = "Equinix-Ashburn-DC2"
  bandwidth_in_gbps   = 10
  encapsulation       = "Dot1Q"
}
