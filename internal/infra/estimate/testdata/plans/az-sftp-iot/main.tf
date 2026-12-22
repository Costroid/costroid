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

# SFTP is charged for every hour it is on.
resource "azurerm_storage_account" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "examplemain"
  account_tier = "Standard"
  account_replication_type = "LRS"
  is_hns_enabled = true
  sftp_enabled = true
}

resource "azurerm_storage_account" "copies" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "examplecopies"
  account_tier = "Standard"
  account_replication_type = "RAGRS"
  is_hns_enabled = true
  sftp_enabled = true
}

resource "azurerm_storage_account" "off" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "exampleoff"
  account_tier = "Standard"
  account_replication_type = "LRS"
  is_hns_enabled = true
  sftp_enabled = false
}

resource "azurerm_storage_account" "copies_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "examplecopieslater"
  account_tier = "Standard"
  account_replication_type = terraform_data.later.output
  is_hns_enabled = true
  sftp_enabled = true
}

resource "azurerm_storage_account_local_user" "partner" {
  name = "partner"
  storage_account_id = azurerm_storage_account.main.id
  ssh_password_enabled = true
}

resource "azurerm_container_registry" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "exampleregistry"
  sku = "Premium"
}

resource "azurerm_container_connected_registry" "site" {
  name = "examplesite"
  container_registry_id = azurerm_container_registry.main.id
  sync_token_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.ContainerRegistry/registries/example/tokens/example"
}

resource "azurerm_container_registry_task" "build" {
  name = "build"
  container_registry_id = azurerm_container_registry.main.id

  platform {
    os = "Linux"
  }

  docker_step {
    dockerfile_path = "Dockerfile"
    context_path = "https://github.com/example/app#main"
    context_access_token = "invented"
    image_names = ["app:latest"]
  }
}

resource "azurerm_digital_twins_instance" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "example"
}

resource "azurerm_digital_twins_instance" "quiet" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "example-quiet"
}

resource "azurerm_iotcentral_application" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "example-main"
  sub_domain = "example-main"
}

resource "azurerm_iotcentral_application" "small" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "example-small"
  sub_domain = "example-small"
  sku = "ST0"
}

resource "azurerm_iotcentral_application" "large" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "example-large"
  sub_domain = "example-large"
  sku = "ST2"
}

resource "azurerm_iotcentral_application" "free" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "example-free"
  sub_domain = "example-free"
  sku = "ST1"
}

resource "azurerm_iotcentral_application" "sku_later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name = "example-sku-later"
  sub_domain = "example-sku-later"
  sku = terraform_data.later.output
}

# A certificate picked by server name is free. One picked by IP address has
# a price.
resource "azurerm_app_service_custom_hostname_binding" "main" {
  hostname = "main.example.com"
  app_service_name = "example"
  resource_group_name = azurerm_resource_group.main.name
}

resource "azurerm_app_service_custom_hostname_binding" "address" {
  hostname = "address.example.com"
  app_service_name = "example"
  resource_group_name = azurerm_resource_group.main.name
  ssl_state = "IpBasedEnabled"
  thumbprint = "0123456789ABCDEF0123456789ABCDEF01234567"
}

resource "azurerm_app_service_custom_hostname_binding" "names" {
  hostname = "names.example.com"
  app_service_name = "example"
  resource_group_name = azurerm_resource_group.main.name
  ssl_state = "SniEnabled"
  thumbprint = "0123456789ABCDEF0123456789ABCDEF01234567"
}

resource "azurerm_app_service_custom_hostname_binding" "state_later" {
  hostname = "state-later.example.com"
  app_service_name = "example"
  resource_group_name = azurerm_resource_group.main.name
  ssl_state = terraform_data.later.output
}

resource "azurerm_app_service_slot_custom_hostname_binding" "state_later" {
  app_service_slot_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/sites/example/slots/next"
  hostname = "later.example.com"
  ssl_state = terraform_data.later.output
}

resource "azurerm_app_service_certificate_binding" "names" {
  hostname_binding_id = azurerm_app_service_custom_hostname_binding.main.id
  certificate_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/certificates/example"
  ssl_state = "SniEnabled"
}

resource "azurerm_app_service_certificate_binding" "address" {
  hostname_binding_id = azurerm_app_service_custom_hostname_binding.main.id
  certificate_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/certificates/example"
  ssl_state = "IpBasedEnabled"
}

resource "azurerm_app_service_certificate_binding" "state_later" {
  hostname_binding_id = azurerm_app_service_custom_hostname_binding.main.id
  certificate_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/certificates/example"
  ssl_state = terraform_data.later.output
}

resource "azurerm_app_service_slot_custom_hostname_binding" "address" {
  app_service_slot_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Web/sites/example/slots/next"
  hostname = "next.example.com"
  ssl_state = "IpBasedEnabled"
  thumbprint = "0123456789ABCDEF0123456789ABCDEF01234567"
}
