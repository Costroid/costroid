// A shop's resource group, deployed in complete mode. The plan beside this file
// is written by hand, from Microsoft's documentation of what-if and the schema
// of its API: no run of Azure made it. It stands for the output of
//
//   az deployment group what-if -g shop -f main.bicep --mode Complete --no-pretty-print
//
// The group also holds a public address the file no longer has, which goes, and
// an elastic pool that another team deploys, which what-if ignores.
@secure()
param dbPassword string

@secure()
param storageSku string

param location string = resourceGroup().location

resource plan 'Microsoft.Web/serverfarms@2024-11-01' = {
  name: 'shop-plan'
  location: location
  kind: 'linux'
  sku: { name: 'P1V3', capacity: 3 }
  properties: { reserved: true }
}

resource site 'Microsoft.Web/sites@2024-11-01' = {
  name: 'shop-web'
  location: location
  kind: 'app,linux'
  properties: {
    serverFarmId: plan.id
    siteConfig: { appSettings: [{ name: 'DB_PASSWORD', value: dbPassword }] }
  }
}

resource server 'Microsoft.Sql/servers@2023-08-01' = {
  name: 'shop-sql'
  location: location
  properties: { administratorLogin: 'shop', version: '12.0' }
}

resource shared 'Microsoft.Sql/servers/elasticPools@2023-08-01' existing = {
  parent: server
  name: 'shared'
}

// In a pool that is there, a database costs nothing of its own.
resource orders 'Microsoft.Sql/servers/databases@2023-08-01' = {
  parent: server
  name: 'orders'
  location: location
  properties: { elasticPoolId: shared.id }
}

resource stock 'Microsoft.Sql/servers/databases@2023-08-01' = {
  parent: server
  name: 'stock'
  location: location
  sku: { name: 'GP_Gen5', tier: 'GeneralPurpose', family: 'Gen5', capacity: 2 }
  properties: { maxSizeBytes: 107374182400, requestedBackupStorageRedundancy: 'Local' }
}

// What-if does not tell a secure parameter, so nobody knows the SKU.
resource images 'Microsoft.Storage/storageAccounts@2025-06-01' = {
  name: 'shopimages'
  location: 'West Europe'
  kind: 'StorageV2'
  sku: { name: storageSku }
  properties: {}
}

// Its name waits for the site, so what-if cannot work it out.
resource reports 'Microsoft.Storage/storageAccounts@2025-06-01' = {
  name: 'shop${uniqueString(site.properties.outboundIpAddresses)}'
  location: location
  kind: 'StorageV2'
  sku: { name: 'Standard_LRS' }
}

// Azure's own answer for the cluster lists every pool, so the pool that is a
// resource of its own is in the plan twice, and counts once.
resource cluster 'Microsoft.ContainerService/managedClusters@2025-05-01' = {
  name: 'shop'
  location: location
  sku: { name: 'Base', tier: 'Standard' }
  properties: {
    agentPoolProfiles: [
      {
        name: 'system'
        mode: 'System'
        count: 1
        vmSize: 'Standard_D2s_v5'
        osDiskType: 'Managed'
        osDiskSizeGB: 128
        osType: 'Linux'
      }
    ]
  }
}

resource user 'Microsoft.ContainerService/managedClusters/agentPools@2025-05-01' = {
  parent: cluster
  name: 'user'
  properties: {
    mode: 'User'
    count: 3
    vmSize: 'Standard_D2s_v5'
    osDiskType: 'Managed'
    osDiskSizeGB: 128
    osType: 'Linux'
  }
}
