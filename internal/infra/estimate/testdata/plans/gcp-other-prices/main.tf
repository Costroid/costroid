terraform {
  required_providers {
    google = { source = "hashicorp/google", version = "8.12.0" }
  }
}

# No Google account: an invented token, which a plan with -refresh=false
# never sends.
provider "google" {
  project      = "costroid-example"
  region       = "europe-west3"
  zone         = "europe-west3-a"
  access_token = "invented-token"
}

# The machines of the cluster run on the node group, which is charged for them.
resource "google_compute_node_template" "hosts" {
  name      = "hosts"
  node_type = "n2-node-80-640"
}

resource "google_compute_node_group" "hosts" {
  name          = "hosts"
  node_template = google_compute_node_template.hosts.id
  initial_size  = 1
}

resource "google_dataproc_cluster" "hosted" {
  name   = "hosted"
  region = "europe-west3"
  cluster_config {
    gce_cluster_config {
      zone             = "europe-west3-a"
      internal_ip_only = true
      node_group_affinity {
        node_group_uri = google_compute_node_group.hosts.name
      }
    }
    master_config {
      num_instances = 1
      machine_type  = "n2-standard-4"
      disk_config {
        boot_disk_type    = "pd-balanced"
        boot_disk_size_gb = 100
      }
    }
    worker_config {
      num_instances = 2
      machine_type  = "n2-standard-8"
      disk_config {
        boot_disk_type    = "pd-balanced"
        boot_disk_size_gb = 200
      }
    }
    preemptible_worker_config {
      num_instances  = 1
      preemptibility = "NON_PREEMPTIBLE"
    }
  }
}

# The reservation is charged for the machine that serves the first model. A
# machine of the second takes one from any reservation with room.
resource "google_compute_reservation" "serving" {
  name                          = "serving"
  zone                          = "europe-west3-a"
  specific_reservation_required = true
  specific_reservation {
    count = 1
    instance_properties {
      machine_type = "g2-standard-12"
    }
  }
}

resource "google_vertex_ai_endpoint_with_model_garden_deployment" "reserved" {
  location             = "europe-west3"
  publisher_model_name = "publishers/google/models/gemma3@gemma-3-1b-it"
  model_config {
    accept_eula = true
  }
  deploy_config {
    dedicated_resources {
      min_replica_count = 1
      machine_spec {
        machine_type      = "g2-standard-12"
        accelerator_type  = "NVIDIA_L4"
        accelerator_count = 1
        reservation_affinity {
          reservation_affinity_type = "SPECIFIC_RESERVATION"
          key                       = "compute.googleapis.com/reservation-name"
          values                    = [google_compute_reservation.serving.id]
        }
      }
    }
  }
}

resource "google_vertex_ai_endpoint_with_model_garden_deployment" "any" {
  location             = "europe-west3"
  publisher_model_name = "publishers/google/models/gemma3@gemma-3-1b-it"
  model_config {
    accept_eula = true
  }
  deploy_config {
    dedicated_resources {
      min_replica_count = 1
      machine_spec {
        machine_type = "e2-standard-4"
        reservation_affinity {
          reservation_affinity_type = "ANY_RESERVATION"
        }
      }
    }
  }
}

# Storage-optimized shards: one price for what is written, and capacity units.
resource "google_vertex_ai_index" "archive" {
  region              = "europe-west3"
  display_name        = "archive"
  index_update_method = "STREAM_UPDATE"
  metadata {
    config {
      dimensions = 768
      shard_size = "SHARD_SIZE_SO_DYNAMIC"
      algorithm_config {
        tree_ah_config {}
      }
    }
  }
}

resource "google_vertex_ai_index_endpoint" "archive" {
  display_name = "archive"
  region       = "europe-west3"
}

resource "google_vertex_ai_index_endpoint_deployed_index" "archive" {
  index_endpoint    = google_vertex_ai_index_endpoint.archive.id
  index             = google_vertex_ai_index.archive.id
  deployed_index_id = "archive"
  region            = "europe-west3"
}

# The project is enrolled in Cloud Armor Enterprise, and the other is not.
resource "google_compute_project_cloud_armor_tier" "enterprise" {
  cloud_armor_tier = "CA_ENTERPRISE_PAYGO"
}

resource "google_compute_security_policy" "shop" {
  name = "shop"
}

resource "google_compute_security_policy_rule" "shop" {
  security_policy = google_compute_security_policy.shop.name
  action          = "deny(403)"
  priority        = 1000
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["198.51.100.0/24"]
    }
  }
}

resource "google_compute_region_security_policy" "portal" {
  name = "portal"
  type = "CLOUD_ARMOR"
}

resource "google_compute_region_security_policy_rule" "portal" {
  region          = "europe-west3"
  security_policy = google_compute_region_security_policy.portal.name
  action          = "deny(403)"
  priority        = 1000
  match {
    versioned_expr = "SRC_IPS_V1"
    config {
      src_ip_ranges = ["198.51.100.0/24"]
    }
  }
}

resource "google_compute_region_security_policy" "packets" {
  name = "packets"
  type = "CLOUD_ARMOR_NETWORK"
}

resource "google_compute_security_policy" "elsewhere" {
  project = "costroid-example-2"
  name    = "elsewhere"
}

# The first changes of a month from Spanner to BigQuery are free. Those of a
# PostgreSQL source are when it is AlloyDB.
resource "google_datastream_stream" "spanner" {
  stream_id    = "spanner"
  location     = "europe-west3"
  display_name = "spanner"
  source_config {
    source_connection_profile = "projects/costroid-example/locations/europe-west3/connectionProfiles/spanner"
    spanner_source_config {
      change_stream_name = "changes"
    }
  }
  destination_config {
    destination_connection_profile = "projects/costroid-example/locations/europe-west3/connectionProfiles/bigquery"
    bigquery_destination_config {
      single_target_dataset {
        dataset_id = "costroid-example:orders"
      }
    }
  }
  backfill_none {}
}

resource "google_datastream_stream" "postgres" {
  stream_id    = "postgres"
  location     = "europe-west3"
  display_name = "postgres"
  source_config {
    source_connection_profile = "projects/costroid-example/locations/europe-west3/connectionProfiles/postgres"
    postgresql_source_config {
      publication      = "changes"
      replication_slot = "changes"
    }
  }
  destination_config {
    destination_connection_profile = "projects/costroid-example/locations/europe-west3/connectionProfiles/bigquery"
    bigquery_destination_config {
      single_target_dataset {
        dataset_id = "costroid-example:orders"
      }
    }
  }
  backfill_none {}
}

# The first authority signs the second. The third waits for a certificate that
# somebody else signs.
resource "google_privateca_ca_pool" "internal" {
  name     = "internal"
  location = "europe-west3"
  tier     = "ENTERPRISE"
}

resource "google_privateca_certificate_authority" "root" {
  certificate_authority_id = "root"
  location                 = "europe-west3"
  pool                     = google_privateca_ca_pool.internal.name
  config {
    subject_config {
      subject {
        organization = "Costroid Example"
        common_name  = "root"
      }
    }
    x509_config {
      ca_options {
        is_ca = true
      }
      key_usage {
        base_key_usage {
          cert_sign = true
        }
        extended_key_usage {}
      }
    }
  }
  key_spec {
    algorithm = "EC_P256_SHA256"
  }
}

resource "google_privateca_certificate_authority" "issuing" {
  certificate_authority_id = "issuing"
  location                 = "europe-west3"
  pool                     = google_privateca_ca_pool.internal.name
  type                     = "SUBORDINATE"
  subordinate_config {
    certificate_authority = google_privateca_certificate_authority.root.name
  }
  config {
    subject_config {
      subject {
        organization = "Costroid Example"
        common_name  = "issuing"
      }
    }
    x509_config {
      ca_options {
        is_ca = true
      }
      key_usage {
        base_key_usage {
          cert_sign = true
        }
        extended_key_usage {}
      }
    }
  }
  key_spec {
    algorithm = "EC_P256_SHA256"
  }
}

resource "google_privateca_certificate_authority" "waiting" {
  certificate_authority_id = "waiting"
  location                 = "europe-west3"
  pool                     = google_privateca_ca_pool.internal.name
  type                     = "SUBORDINATE"
  config {
    subject_config {
      subject {
        organization = "Costroid Example"
        common_name  = "waiting"
      }
    }
    x509_config {
      ca_options {
        is_ca = true
      }
      key_usage {
        base_key_usage {
          cert_sign = true
        }
        extended_key_usage {}
      }
    }
  }
  key_spec {
    algorithm = "EC_P256_SHA256"
  }
}

# A bucket with folders.
resource "google_storage_bucket" "folders" {
  name                        = "costroid-example-folders"
  location                    = "EUROPE-WEST3"
  uniform_bucket_level_access = true
  hierarchical_namespace {
    enabled = true
  }
}

# A gateway for load balancers, and one that takes its address from a resource
# of its own.
resource "google_compute_network" "main" {
  name = "main"
}

resource "google_compute_router" "main" {
  name    = "main"
  network = google_compute_network.main.name
}

resource "google_compute_router_nat" "balancers" {
  name                               = "balancers"
  router                             = google_compute_router.main.name
  nat_ip_allocate_option             = "AUTO_ONLY"
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"
  endpoint_types                     = ["ENDPOINT_TYPE_MANAGED_PROXY_LB"]
}

resource "google_compute_address" "handed" {
  name = "handed"
}

resource "google_compute_router_nat_address" "handed" {
  router     = google_compute_router.main.name
  router_nat = "elsewhere"
  nat_ips    = [google_compute_address.handed.self_link]
}

# The databases of an N4 machine, and of Enterprise Plus by its tier alone.
resource "google_sql_database_instance" "n4" {
  name             = "n4"
  database_version = "POSTGRES_18"
  settings {
    tier      = "db-custom-N4-4-16384"
    edition   = "ENTERPRISE"
    disk_size = 100
  }
}

resource "google_sql_database_instance" "plus" {
  name             = "plus"
  database_version = "POSTGRES_18"
  settings {
    tier      = "db-perf-optimized-N-2"
    disk_size = 100
  }
}

# The fee of a workbench has another name in Santiago.
resource "google_workbench_instance" "santiago" {
  name     = "santiago"
  location = "southamerica-west1-a"
  gce_setup {
    machine_type = "e2-standard-4"
  }
}

# Charges that are named and not priced.
resource "google_compute_instance_template" "standby" {
  name_prefix  = "standby-"
  machine_type = "e2-medium"
  disk {
    source_image = "debian-cloud/debian-12"
    disk_size_gb = 100
  }
  network_interface {
    network = google_compute_network.main.name
  }
}

resource "google_compute_instance_group_manager" "standby" {
  name                  = "standby"
  base_instance_name    = "standby"
  target_size           = 2
  target_stopped_size   = 3
  target_suspended_size = 1
  version {
    instance_template = google_compute_instance_template.standby.id
  }
}

resource "google_compute_region_instance_group_manager" "standby" {
  name                = "standby"
  base_instance_name  = "standby"
  target_size         = 3
  target_stopped_size = 1
  version {
    instance_template = google_compute_instance_template.standby.id
  }
}

resource "google_compute_disk" "confidential" {
  name                        = "confidential"
  type                        = "hyperdisk-balanced"
  size                        = 100
  provisioned_iops            = 5000
  provisioned_throughput      = 300
  enable_confidential_compute = true
  disk_encryption_key {
    kms_key_self_link = "projects/costroid-example/locations/europe-west3/keyRings/disks/cryptoKeys/disks"
  }
}

resource "google_netapp_storage_pool" "unified" {
  name          = "unified"
  location      = "europe-west4"
  service_level = "FLEX"
  type          = "UNIFIED"
  capacity_gib  = "1024"
  network       = google_compute_network.main.id
}

resource "google_netapp_volume_replication" "unified" {
  name                 = "unified"
  location             = "europe-west3"
  volume_name          = "orders"
  replication_schedule = "EVERY_10_MINUTES"
  destination_volume_parameters {
    storage_pool = google_netapp_storage_pool.unified.id
  }
}

resource "google_firestore_database" "orders" {
  name             = "orders"
  location_id      = "europe-west3"
  type             = "FIRESTORE_NATIVE"
  database_edition = "ENTERPRISE"
}

resource "google_firestore_backup_schedule" "orders" {
  database  = google_firestore_database.orders.name
  retention = "604800s"
  daily_recurrence {}
}
