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

resource "azurerm_storage_account" "main" {
  name                     = "examplemain"
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
}

resource "azurerm_storage_container" "main" {
  name               = "clusters"
  storage_account_id = azurerm_storage_account.main.id
}

# Runs two edge nodes beside the others.
resource "azurerm_hdinsight_hadoop_cluster" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-hadoop-main"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    hadoop = "3.3"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_D13_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_D12_V2"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 3
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    edge_node {
      vm_size               = "Standard_A4_V2"
      target_instance_count = 2

      install_script_action {
        name = "tools"
        uri  = "https://example.com/tools.sh"
      }
    }
  }
}

# Scales by itself between 2 and 9 workers.
resource "azurerm_hdinsight_hadoop_cluster" "scales" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-hadoop-scales"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    hadoop = "3.3"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_E4_V3"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_E8s_V3"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 4

      autoscale {
        capacity {
          min_instance_count = 2
          max_instance_count = 9
        }
      }
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

# Scales by the hours of the day, from the workers it starts with.
resource "azurerm_hdinsight_hadoop_cluster" "days" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-hadoop-days"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    hadoop = "3.3"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_E4_V3"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_E4_V3"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 2

      autoscale {
        recurrence {
          timezone = "Turkey Standard Time"

          schedule {
            days                  = ["Monday"]
            time                  = "08:00"
            target_instance_count = 6
          }
        }
      }
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

# Azure states no price for a node of any of its sizes.
resource "azurerm_hdinsight_hadoop_cluster" "unnamed" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-hadoop-unnamed"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    hadoop = "3.3"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_DS12_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_DS12_V2"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 3
    }

    zookeeper_node {
      vm_size  = "Standard_DS12_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    edge_node {
      vm_size               = "Standard_DS12_V2"
      target_instance_count = 2

      install_script_action {
        name = "tools"
        uri  = "https://example.com/tools.sh"
      }
    }
  }
}

# Pays for the Enterprise Security Package as well.
resource "azurerm_hdinsight_spark_cluster" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-spark-main"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Premium"

  component_version {
    spark = "3.3"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_E4ads_V5"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_E4ads_V5"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 3
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

# Its ZooKeeper nodes are of size A1, which Azure does not charge for.
resource "azurerm_hdinsight_spark_cluster" "scales" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-spark-scales"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    spark = "3.3"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_E4_V3"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_E8s_V3"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 4

      autoscale {
        capacity {
          min_instance_count = 2
          max_instance_count = 9
        }
      }
    }

    zookeeper_node {
      vm_size  = "Small"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

# Its usage file says how many workers it runs.
resource "azurerm_hdinsight_spark_cluster" "days" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-spark-days"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    spark = "3.3"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_E4_V3"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_E4_V3"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 2

      autoscale {
        recurrence {
          timezone = "Turkey Standard Time"

          schedule {
            days                  = ["Monday"]
            time                  = "08:00"
            target_instance_count = 6
          }
        }
      }
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

resource "azurerm_hdinsight_spark_cluster" "unnamed" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-spark-unnamed"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    spark = "3.3"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_DS12_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_DS12_V2"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 3
    }

    zookeeper_node {
      vm_size  = "Standard_DS12_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

# A size and a count the plan does not know until apply.
resource "azurerm_hdinsight_spark_cluster" "later" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-spark-later"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    spark = "3.3"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = terraform_data.later.output
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_E4_V3"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = length(terraform_data.later.output) + 2
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

resource "azurerm_hdinsight_hbase_cluster" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-hbase-main"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    hbase = "2.4"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_D4a_V4"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_D4a_V4"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 3
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

resource "azurerm_hdinsight_hbase_cluster" "days" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-hbase-days"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    hbase = "2.4"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_D4a_V4"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_D4a_V4"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 2

      autoscale {
        recurrence {
          timezone = "Turkey Standard Time"

          schedule {
            days                  = ["Monday"]
            time                  = "08:00"
            target_instance_count = 6
          }
        }
      }
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

resource "azurerm_hdinsight_hbase_cluster" "unnamed" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-hbase-unnamed"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    hbase = "2.4"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_DS12_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_DS12_V2"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 3
    }

    zookeeper_node {
      vm_size  = "Standard_DS12_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

resource "azurerm_hdinsight_interactive_query_cluster" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-interactive-query-main"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    interactive_hive = "3.1"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_D13_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_D13_V2"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 3
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

resource "azurerm_hdinsight_interactive_query_cluster" "days" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-interactive-query-days"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    interactive_hive = "3.1"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_D13_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_D13_V2"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 2

      autoscale {
        recurrence {
          timezone = "Turkey Standard Time"

          schedule {
            days                  = ["Monday"]
            time                  = "08:00"
            target_instance_count = 6
          }
        }
      }
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

resource "azurerm_hdinsight_interactive_query_cluster" "unnamed" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-interactive-query-unnamed"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    interactive_hive = "3.1"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_DS12_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size               = "Standard_DS12_V2"
      username              = "nodes"
      password              = "Example-Password-1"
      target_instance_count = 3
    }

    zookeeper_node {
      vm_size  = "Standard_DS12_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

# Each worker has two disks of 1 TB.
resource "azurerm_hdinsight_kafka_cluster" "main" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-kafka-main"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    kafka = "3.2"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  roles {
    head_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size                  = "Standard_E4_V3"
      username                 = "nodes"
      password                 = "Example-Password-1"
      target_instance_count    = 3
      number_of_disks_per_node = 2
    }

    zookeeper_node {
      vm_size  = "Standard_A2_V2"
      username = "nodes"
      password = "Example-Password-1"
    }
  }
}

# Runs the REST proxy on nodes of its own.
resource "azurerm_hdinsight_kafka_cluster" "unnamed" {
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  name                = "example-kafka-unnamed"
  cluster_version     = "5.1"
  tls_min_version     = "1.2"
  tier                = "Standard"

  component_version {
    kafka = "3.2"
  }

  gateway {
    username = "gateway"
    password = "Example-Password-1"
  }

  storage_account {
    storage_container_url = azurerm_storage_container.main.url
    storage_account_key   = azurerm_storage_account.main.primary_access_key
    is_default            = true
  }

  rest_proxy {
    security_group_id   = "00000000-0000-0000-0000-000000000000"
    security_group_name = "example"
  }

  roles {
    head_node {
      vm_size  = "Standard_DS12_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    worker_node {
      vm_size                  = "Standard_DS12_V2"
      username                 = "nodes"
      password                 = "Example-Password-1"
      target_instance_count    = 3
      number_of_disks_per_node = 2
    }

    zookeeper_node {
      vm_size  = "Standard_DS12_V2"
      username = "nodes"
      password = "Example-Password-1"
    }

    kafka_management_node {
      vm_size = "Standard_D4_V2"
    }
  }
}
