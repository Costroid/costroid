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
  access_token = "invented-token"
}

# Its output is known only after the apply.
resource "terraform_data" "later" {
  input = "later"
}

resource "google_network_connectivity_hub" "main" {
  name = "main"
}

resource "google_network_connectivity_spoke" "apps" {
  name     = "apps"
  location = "global"
  hub      = google_network_connectivity_hub.main.id
  linked_vpc_network {
    uri = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/networks/apps"
  }
}

resource "google_network_connectivity_spoke" "data" {
  name     = "data"
  location = "global"
  hub      = google_network_connectivity_hub.main.id
  linked_vpc_network {
    uri = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/networks/data"
  }
}

resource "google_network_connectivity_spoke" "vpn_a" {
  name     = "vpn-a"
  location = "europe-west3"
  hub      = google_network_connectivity_hub.main.id
  linked_vpn_tunnels {
    uris                       = ["https://www.googleapis.com/compute/v1/projects/costroid-example/regions/europe-west3/vpnTunnels/vpn-a"]
    site_to_site_data_transfer = true
  }
}

resource "google_network_connectivity_spoke" "vpn_b" {
  name     = "vpn-b"
  location = "europe-west3"
  hub      = google_network_connectivity_hub.main.id
  linked_vpn_tunnels {
    uris                       = ["https://www.googleapis.com/compute/v1/projects/costroid-example/regions/europe-west3/vpnTunnels/vpn-b"]
    site_to_site_data_transfer = false
  }
}

resource "google_network_connectivity_spoke" "producer" {
  name     = "producer"
  location = "global"
  hub      = google_network_connectivity_hub.main.id
  linked_producer_vpc_network {
    network = "https://www.googleapis.com/compute/v1/projects/costroid-example/global/networks/apps"
    peering = "servicenetworking-googleapis-com"
  }
}

resource "google_network_connectivity_spoke" "vpn_c" {
  name     = "vpn-c"
  location = "me-west1"
  hub      = google_network_connectivity_hub.main.id
  linked_vpn_tunnels {
    uris                       = ["https://www.googleapis.com/compute/v1/projects/costroid-example/regions/me-west1/vpnTunnels/vpn-c"]
    site_to_site_data_transfer = true
  }
}

resource "google_network_connectivity_spoke" "vpn_d" {
  name     = "vpn-d"
  location = "europe-west3"
  hub      = google_network_connectivity_hub.main.id
  linked_vpn_tunnels {
    uris                       = ["https://www.googleapis.com/compute/v1/projects/costroid-example/regions/europe-west3/vpnTunnels/vpn-d"]
    site_to_site_data_transfer = true
  }
}

resource "google_network_connectivity_spoke" "interconnect" {
  name     = "interconnect"
  location = "europe-west3"
  hub      = google_network_connectivity_hub.main.id
  linked_interconnect_attachments {
    uris                       = ["https://www.googleapis.com/compute/v1/projects/costroid-example/regions/europe-west3/interconnectAttachments/a"]
    site_to_site_data_transfer = true
  }
}

resource "google_network_connectivity_spoke" "router" {
  name     = "router"
  location = "europe-west3"
  hub      = google_network_connectivity_hub.main.id
  linked_router_appliance_instances {
    site_to_site_data_transfer = true
    instances {
      virtual_machine = "https://www.googleapis.com/compute/v1/projects/costroid-example/zones/europe-west3-a/instances/router"
      ip_address      = "10.0.0.2"
    }
  }
}

resource "google_network_connectivity_regional_endpoint" "storage" {
  name              = "storage"
  location          = "europe-west3"
  target_google_api = "storage.europe-west3.rep.googleapis.com"
  access_type       = "REGIONAL"
  network           = "projects/costroid-example/global/networks/apps"
  subnetwork        = "projects/costroid-example/regions/europe-west3/subnetworks/apps"
}

resource "google_cloud_ids_endpoint" "main" {
  name     = "main"
  location = "europe-west3-a"
  network  = "projects/costroid-example/global/networks/apps"
  severity = "INFORMATIONAL"
}

resource "google_cloud_ids_endpoint" "unstated" {
  name     = "unstated"
  location = "europe-west3-b"
  network  = "projects/costroid-example/global/networks/data"
  severity = "INFORMATIONAL"
}

resource "google_backup_dr_backup_vault" "main" {
  location                                   = "europe-west3"
  backup_vault_id                            = "main"
  backup_minimum_enforced_retention_duration = "100000s"
}

resource "google_backup_dr_backup_vault" "unstated" {
  location                                   = "europe-west3"
  backup_vault_id                            = "unstated"
  backup_minimum_enforced_retention_duration = "100000s"
}

resource "google_backup_dr_backup_plan" "daily" {
  location       = "europe-west3"
  backup_plan_id = "daily"
  resource_type  = "compute.googleapis.com/Disk"
  backup_vault   = google_backup_dr_backup_vault.main.id
  backup_rules {
    rule_id               = "daily"
    backup_retention_days = 14
    standard_schedule {
      recurrence_type = "DAILY"
      time_zone       = "UTC"
      backup_window {
        start_hour_of_day = 0
        end_hour_of_day   = 6
      }
    }
  }
}

resource "google_compute_disk" "data" {
  name = "data"
  zone = "europe-west3-a"
  type = "pd-balanced"
  size = 200
}

resource "google_compute_region_disk" "shared" {
  name          = "shared"
  region        = "europe-west3"
  type          = "pd-balanced"
  size          = 300
  replica_zones = ["europe-west3-a", "europe-west3-b"]
}

resource "google_backup_dr_backup_plan_association" "disk" {
  location                   = "europe-west3"
  backup_plan_association_id = "disk"
  resource_type              = "compute.googleapis.com/Disk"
  resource                   = google_compute_disk.data.id
  backup_plan                = google_backup_dr_backup_plan.daily.name
}

resource "google_backup_dr_backup_plan_association" "regional_disk" {
  location                   = "europe-west3"
  backup_plan_association_id = "regional-disk"
  resource_type              = "compute.googleapis.com/RegionDisk"
  resource                   = google_compute_region_disk.shared.id
  backup_plan                = google_backup_dr_backup_plan.daily.name
}

resource "google_backup_dr_backup_plan_association" "outside" {
  location                   = "europe-west3"
  backup_plan_association_id = "outside"
  resource_type              = "compute.googleapis.com/Disk"
  resource                   = "projects/costroid-example/zones/europe-west3-a/disks/logs"
  backup_plan                = google_backup_dr_backup_plan.daily.name
}

resource "google_backup_dr_backup_plan_association" "vm" {
  location                   = "europe-west3"
  backup_plan_association_id = "vm"
  resource_type              = "compute.googleapis.com/Instance"
  resource                   = "projects/costroid-example/zones/europe-west3-a/instances/app"
  backup_plan                = google_backup_dr_backup_plan.daily.name
}

resource "google_backup_dr_backup_plan_association" "sql" {
  location                   = "europe-west3"
  backup_plan_association_id = "sql"
  resource_type              = "sqladmin.googleapis.com/Instance"
  resource                   = "projects/costroid-example/instances/orders"
  backup_plan                = google_backup_dr_backup_plan.daily.name
}

resource "google_backup_dr_backup_plan_association" "files" {
  location                   = "europe-west3"
  backup_plan_association_id = "files"
  resource_type              = "file.googleapis.com/Instance"
  resource                   = "projects/costroid-example/locations/europe-west3/instances/files"
  backup_plan                = google_backup_dr_backup_plan.daily.name
}

resource "google_backup_dr_backup_plan_association" "volume" {
  location                   = "europe-west3"
  backup_plan_association_id = "volume"
  resource_type              = "netapp.googleapis.com/Volume"
  resource                   = "projects/costroid-example/locations/europe-west3/volumes/share"
  backup_plan                = google_backup_dr_backup_plan.daily.name
}

resource "google_backup_dr_backup_plan_association" "later" {
  location                   = "europe-west3"
  backup_plan_association_id = "later"
  resource_type              = terraform_data.later.output
  resource                   = "projects/costroid-example/x"
  backup_plan                = google_backup_dr_backup_plan.daily.name
}
