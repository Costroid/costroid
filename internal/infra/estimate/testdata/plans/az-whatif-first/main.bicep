param location string = resourceGroup().location

// Runs on one instance today.
resource plan 'Microsoft.Web/serverfarms@2024-11-01' = {
  name: 'shop-plan'
  location: location
  kind: 'linux'
  sku: { name: 'P1V3', capacity: 2 }
  properties: { reserved: true }
}

resource site 'Microsoft.Web/sites@2024-11-01' = {
  name: 'shop-web'
  location: location
  kind: 'app,linux'
  properties: { serverFarmId: plan.id }
}

resource cache 'Microsoft.Cache/redis@2024-11-01' = {
  name: 'shop-cache'
  location: location
  properties: {
    sku: { name: 'Standard', family: 'C', capacity: 1 }
  }
}
