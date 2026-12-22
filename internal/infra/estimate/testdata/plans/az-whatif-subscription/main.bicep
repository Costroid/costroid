// Two groups of a subscription, each through a module. The plan beside this file
// is written by hand, from Microsoft's documentation of what-if and the schema
// of its API: no run of Azure made it. It has the form Azure's API answers with,
// whose lists stand under properties.
targetScope = 'subscription'

extension microsoftGraphV1

resource eu 'Microsoft.Resources/resourceGroups@2024-03-01' = {
  name: 'shop-eu'
  location: 'westeurope'
}

resource jobs 'Microsoft.Resources/resourceGroups@2024-03-01' = {
  name: 'shop-jobs'
  location: 'northeurope'
}

// The module takes its location from the group, which is not there yet, so
// what-if leaves resourceGroup().location as it is. It holds a plan, and an SQL
// server with a database written inside it.
module web 'web.bicep' = {
  scope: eu
  name: 'web'
}

// What-if does not open a template spec, so nothing of it is in the plan.
module network 'ts:00000000-0000-0000-0000-000000000000/specs/network:3' = {
  scope: eu
  name: 'network'
}

// The plan of this module has the symbolic name and the name of the other's.
module jobsPlan 'jobs.bicep' = {
  scope: jobs
  name: 'jobs'
}

// What-if could not work out this module, and warns of it.
module alerts 'alerts.bicep' = {
  scope: jobs
  name: 'alerts'
  params: { target: jobsPlan.outputs.address }
}

resource login 'Microsoft.Graph/applications@v1.0' = {
  displayName: 'Shop'
  uniqueName: 'shop'
}
