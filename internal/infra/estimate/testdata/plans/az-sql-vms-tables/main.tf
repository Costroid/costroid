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

# Images with SQL Server in them, whose licence is named. The editions for
# developers, Express and a licence of the customer add nothing.
resource "azurerm_windows_virtual_machine" "enterprise" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "enterprise"
  size                  = "Standard_D4s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/enterprise"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "enterprise-gen2"
    version   = "latest"
  }
}

resource "azurerm_windows_virtual_machine" "later" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "later"
  size                  = "Standard_D4s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/later"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = terraform_data.later.output
    version   = "latest"
  }
}

resource "azurerm_windows_virtual_machine" "developer" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "developer"
  size                  = "Standard_D4s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/developer"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "sqldev-gen2"
    version   = "latest"
  }
}

resource "azurerm_windows_virtual_machine" "express" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "express"
  size                  = "Standard_D4s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/express"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "express-gen2"
    version   = "latest"
  }
}

resource "azurerm_windows_virtual_machine" "own_licence" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "own-licence"
  size                  = "Standard_D4s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/own-licence"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2019-ws2019-byol"
    sku       = "standard"
    version   = "latest"
  }
}

resource "azurerm_windows_virtual_machine" "hybrid" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "hybrid"
  size                  = "Standard_D4s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/hybrid"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "standard-gen2"
    version   = "latest"
  }
}

resource "azurerm_mssql_virtual_machine" "hybrid" {
  virtual_machine_id = azurerm_windows_virtual_machine.hybrid.id
  sql_license_type   = "AHUB"
}

resource "azurerm_windows_virtual_machine" "replica" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "replica"
  size                  = "Standard_D4s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/replica"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "standard-gen2"
    version   = "latest"
  }
}

resource "azurerm_mssql_virtual_machine" "replica" {
  virtual_machine_id = azurerm_windows_virtual_machine.replica.id
  sql_license_type   = "DR"
}

resource "azurerm_windows_virtual_machine" "managed" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "managed"
  size                  = "Standard_D4s_v5"
  admin_username        = "ops"
  admin_password        = "Invented-Password-1"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/managed"]

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "web-gen2"
    version   = "latest"
  }
}

resource "azurerm_mssql_virtual_machine" "managed" {
  virtual_machine_id = azurerm_windows_virtual_machine.managed.id
}

resource "azurerm_virtual_machine_extension" "agent" {
  name                 = "agent"
  virtual_machine_id   = azurerm_windows_virtual_machine.enterprise.id
  publisher            = "Microsoft.Azure.Monitor"
  type                 = "AzureMonitorWindowsAgent"
  type_handler_version = "1.10"
}

resource "azurerm_windows_virtual_machine_scale_set" "reports" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "reports"
  sku                 = "Standard_D2s_v5"
  instances           = 2
  admin_username      = "ops"
  admin_password      = "Invented-Password-1"

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  network_interface {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/example"
    }
  }

  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "standard-gen2"
    version   = "latest"
  }
}

resource "azurerm_windows_virtual_machine_scale_set" "developer" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "reports"
  sku                 = "Standard_D2s_v5"
  instances           = 2
  admin_username      = "ops"
  admin_password      = "Invented-Password-1"

  os_disk {
    caching              = "ReadWrite"
    storage_account_type = "Premium_LRS"
    disk_size_gb         = 128
  }

  network_interface {
    name    = "main"
    primary = true

    ip_configuration {
      name      = "main"
      primary   = true
      subnet_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/virtualNetworks/example/subnets/example"
    }
  }

  source_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2022-ws2022"
    sku       = "sqldev-gen2"
    version   = "latest"
  }
}

resource "azurerm_virtual_machine" "older" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "older"
  vm_size               = "Standard_D2s_v5"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/older"]

  storage_os_disk {
    name              = "older"
    create_option     = "FromImage"
    managed_disk_type = "Premium_LRS"
    disk_size_gb      = 128
  }

  storage_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2019-ws2019"
    sku       = "standard"
    version   = "latest"
  }

  os_profile {
    computer_name  = "older"
    admin_username = "ops"
    admin_password = "Invented-Password-1"
  }

  os_profile_windows_config {
  }
}

resource "azurerm_virtual_machine" "older_express" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "older-express"
  vm_size               = "Standard_D2s_v5"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/older-express"]

  storage_os_disk {
    name              = "older-express"
    create_option     = "FromImage"
    managed_disk_type = "Premium_LRS"
    disk_size_gb      = 128
  }

  storage_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2019-ws2019"
    sku       = "express"
    version   = "latest"
  }

  os_profile {
    computer_name  = "older-express"
    admin_username = "ops"
    admin_password = "Invented-Password-1"
  }

  os_profile_windows_config {
  }
}

resource "azurerm_virtual_machine" "older_hybrid" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  name                  = "older-hybrid"
  vm_size               = "Standard_D2s_v5"
  network_interface_ids = ["/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkInterfaces/older-hybrid"]

  storage_os_disk {
    name              = "older-hybrid"
    create_option     = "FromImage"
    managed_disk_type = "Premium_LRS"
    disk_size_gb      = 128
  }

  storage_image_reference {
    publisher = "MicrosoftSQLServer"
    offer     = "sql2019-ws2019"
    sku       = "enterprise"
    version   = "latest"
  }

  os_profile {
    computer_name  = "older-hybrid"
    admin_username = "ops"
    admin_password = "Invented-Password-1"
  }

  os_profile_windows_config {
  }
}

resource "azurerm_mssql_virtual_machine" "older_hybrid" {
  virtual_machine_id = azurerm_virtual_machine.older_hybrid.id
  sql_license_type   = "AHUB"
}

resource "azurerm_log_analytics_workspace" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-main"
  sku                 = "PerGB2018"
  retention_in_days   = 90
}

resource "azurerm_log_analytics_workspace" "short" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-short"
  sku                 = "PerGB2018"
}

resource "azurerm_log_analytics_solution" "containers" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  solution_name         = "ContainerInsights"
  workspace_resource_id = azurerm_log_analytics_workspace.main.id
  workspace_name        = azurerm_log_analytics_workspace.main.name

  plan {
    publisher = "Microsoft"
    product   = "OMSGallery/ContainerInsights"
  }
}

resource "azurerm_log_analytics_solution" "sentinel" {
  resource_group_name   = azurerm_resource_group.main.name
  location              = azurerm_resource_group.main.location
  solution_name         = "SecurityInsights"
  workspace_resource_id = azurerm_log_analytics_workspace.main.id
  workspace_name        = azurerm_log_analytics_workspace.main.name

  plan {
    publisher = "Microsoft"
    product   = "OMSGallery/SecurityInsights"
  }
}

resource "azurerm_log_analytics_workspace_table" "basic" {
  name                    = "ContainerLogV2"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  plan                    = "Basic"
  total_retention_in_days = 365
}

resource "azurerm_log_analytics_workspace_table" "quiet" {
  name         = "AppTraces"
  workspace_id = azurerm_log_analytics_workspace.main.id
  plan         = "Basic"
}

resource "azurerm_log_analytics_workspace_table" "same" {
  name                    = "AppRequests"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  retention_in_days       = 90
  total_retention_in_days = 90
}

resource "azurerm_log_analytics_workspace_table" "plan_later" {
  name         = "AppEvents"
  workspace_id = azurerm_log_analytics_workspace.main.id
  plan         = terraform_data.later.output
}

resource "azurerm_log_analytics_workspace_table_custom_log" "orders" {
  name                    = "Orders_CL"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  retention_in_days       = 60
  total_retention_in_days = 730

  column {
    name = "TimeGenerated"
    type = "dateTime"
  }
}

resource "azurerm_log_analytics_workspace_table_custom_log" "cheap" {
  name         = "Cheap_CL"
  workspace_id = azurerm_log_analytics_workspace.main.id
  plan         = "Basic"

  column {
    name = "TimeGenerated"
    type = "dateTime"
  }
}

resource "azurerm_log_analytics_workspace_table_microsoft" "alerts" {
  name                    = "Alert"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  total_retention_in_days = 180

  column {
    name = "Note_CF"
    type = "dateTime"
  }
}

# The workspace keeps its data for 90 days, and one that states nothing for
# 30, so a table kept as long has no long-term retention.
resource "azurerm_log_analytics_workspace_table" "month_equal" {
  name                    = "AppEqual"
  workspace_id            = azurerm_log_analytics_workspace.short.id
  total_retention_in_days = 30
}

resource "azurerm_log_analytics_workspace_table" "month_longer" {
  name                    = "AppLonger"
  workspace_id            = azurerm_log_analytics_workspace.short.id
  total_retention_in_days = 31
}

resource "azurerm_log_analytics_workspace_table_custom_log" "month_equal" {
  name                    = "Equal_CL"
  workspace_id            = azurerm_log_analytics_workspace.short.id
  total_retention_in_days = 30

  column {
    name = "TimeGenerated"
    type = "dateTime"
  }
}

resource "azurerm_log_analytics_workspace_table_custom_log" "month_longer" {
  name                    = "Longer_CL"
  workspace_id            = azurerm_log_analytics_workspace.short.id
  total_retention_in_days = 31

  column {
    name = "TimeGenerated"
    type = "dateTime"
  }
}

resource "azurerm_log_analytics_workspace_table_microsoft" "month_equal" {
  name                    = "Usage"
  workspace_id            = azurerm_log_analytics_workspace.short.id
  total_retention_in_days = 30

  column {
    name = "Note_CF"
    type = "dateTime"
  }
}

resource "azurerm_log_analytics_workspace_table_microsoft" "month_longer" {
  name                    = "Operation"
  workspace_id            = azurerm_log_analytics_workspace.short.id
  total_retention_in_days = 31

  column {
    name = "Note_CF"
    type = "dateTime"
  }
}

resource "azurerm_log_analytics_workspace_table" "workspace" {
  name                    = "AppDependencies"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  total_retention_in_days = 90
}

resource "azurerm_log_analytics_workspace_table_custom_log" "workspace" {
  name                    = "Workspace_CL"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  total_retention_in_days = 90

  column {
    name = "TimeGenerated"
    type = "dateTime"
  }
}

resource "azurerm_log_analytics_workspace_table_microsoft" "workspace" {
  name                    = "InsightsMetrics"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  total_retention_in_days = 90

  column {
    name = "Note_CF"
    type = "dateTime"
  }
}

resource "azurerm_log_analytics_workspace_table" "basic_equal" {
  name                    = "BasicEqual"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  plan                    = "Basic"
  total_retention_in_days = 30
}

resource "azurerm_log_analytics_workspace_table" "basic_longer" {
  name                    = "BasicLonger"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  plan                    = "Basic"
  total_retention_in_days = 31
}

resource "azurerm_log_analytics_workspace_table_custom_log" "basic_equal" {
  name                    = "BasicEqual_CL"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  plan                    = "Basic"
  total_retention_in_days = 30

  column {
    name = "TimeGenerated"
    type = "dateTime"
  }
}

resource "azurerm_log_analytics_workspace_table_custom_log" "basic_longer" {
  name                    = "BasicLonger_CL"
  workspace_id            = azurerm_log_analytics_workspace.main.id
  plan                    = "Basic"
  total_retention_in_days = 31

  column {
    name = "TimeGenerated"
    type = "dateTime"
  }
}

# Two sources to two addresses in two ways are eight tests, and a group that
# is off has none.
resource "azurerm_network_connection_monitor" "main" {
  name               = "example-main"
  network_watcher_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkWatchers/example"
  location           = azurerm_resource_group.main.location

  endpoint {
    name    = "app"
    address = "app.example.com"
  }

  endpoint {
    name    = "worker"
    address = "worker.example.com"
  }

  endpoint {
    name    = "shop"
    address = "shop.example.com"
  }

  endpoint {
    name    = "bank"
    address = "bank.example.com"
  }

  test_configuration {
    name     = "https"
    protocol = "Http"

    http_configuration {
      port = 443
    }
  }

  test_configuration {
    name     = "ping"
    protocol = "Icmp"

    icmp_configuration {
    }
  }

  test_group {
    name                     = "all"
    source_endpoints         = ["app", "worker"]
    destination_endpoints    = ["shop", "bank"]
    test_configuration_names = ["https", "ping"]
  }

  test_group {
    name                     = "off"
    source_endpoints         = ["app"]
    destination_endpoints    = ["shop"]
    test_configuration_names = ["https"]
    enabled                  = false
  }
}

resource "azurerm_network_connection_monitor" "many" {
  name               = "example-many"
  network_watcher_id = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/networkWatchers/example"
  location           = azurerm_resource_group.main.location

  endpoint {
    name    = "app"
    address = "app.example.com"
  }

  endpoint {
    name    = "shop"
    address = "shop.example.com"
  }

  endpoint {
    name    = "bank"
    address = "bank.example.com"
  }

  test_configuration {
    name     = "https"
    protocol = "Http"

    http_configuration {
      port = 443
    }
  }

  test_configuration {
    name     = "ping"
    protocol = "Icmp"

    icmp_configuration {
    }
  }

  test_group {
    name                     = "one"
    source_endpoints         = ["app"]
    destination_endpoints    = ["shop", "bank"]
    test_configuration_names = ["https"]
  }

  test_group {
    name                     = "two"
    source_endpoints         = ["app"]
    destination_endpoints    = ["bank"]
    test_configuration_names = ["https", "ping"]
    enabled                  = true
  }
}
