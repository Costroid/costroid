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

resource "google_compute_network" "main" {
  name = "main"
}

resource "google_netapp_storage_pool" "standard" {
  name          = "standard"
  location      = "europe-west3"
  service_level = "STANDARD"
  capacity_gib  = "2048"
  network       = google_compute_network.main.id
}

resource "google_netapp_storage_pool" "premium" {
  name          = "premium"
  location      = "europe-west3"
  service_level = "PREMIUM"
  capacity_gib  = "4096"
  network       = google_compute_network.main.id
}

resource "google_netapp_storage_pool" "extreme_tiered" {
  name          = "extreme-tiered"
  location      = "europe-west3"
  service_level = "EXTREME"
  capacity_gib  = "10240"
  network       = google_compute_network.main.id

  allow_auto_tiering = true
}

resource "google_netapp_storage_pool" "premium_tiered" {
  name          = "premium-tiered"
  location      = "europe-west3"
  service_level = "PREMIUM"
  capacity_gib  = "4096"
  network       = google_compute_network.main.id

  allow_auto_tiering = true
}

resource "google_netapp_storage_pool" "mostly_cold" {
  name          = "mostly-cold"
  location      = "europe-west3"
  service_level = "PREMIUM"
  capacity_gib  = "3000"
  network       = google_compute_network.main.id

  allow_auto_tiering = true
}

resource "google_netapp_storage_pool" "zonal" {
  name          = "zonal"
  location      = "europe-west3-a"
  service_level = "FLEX"
  capacity_gib  = "1024"
  network       = google_compute_network.main.id
}

resource "google_netapp_storage_pool" "regional" {
  name          = "regional"
  location      = "europe-west3"
  service_level = "FLEX"
  capacity_gib  = "1536"
  network       = google_compute_network.main.id

  zone         = "europe-west3-a"
  replica_zone = "europe-west3-b"
}

resource "google_netapp_storage_pool" "zonal_custom" {
  name          = "zonal-custom"
  location      = "europe-west3-a"
  service_level = "FLEX"
  capacity_gib  = "2048"
  network       = google_compute_network.main.id

  custom_performance_enabled = true
  total_throughput_mibps     = "200"
  total_iops                 = "5000"
}

resource "google_netapp_storage_pool" "regional_custom" {
  name          = "regional-custom"
  location      = "europe-west3"
  service_level = "FLEX"
  capacity_gib  = "4096"
  network       = google_compute_network.main.id

  custom_performance_enabled = true
  total_throughput_mibps     = "64"
  total_iops                 = "1024"
  allow_auto_tiering         = true
  hot_tier_size_gib          = "1024"
  zone                       = "europe-west3-a"
  replica_zone               = "europe-west3-b"
}

resource "google_netapp_storage_pool" "regional_plain" {
  name          = "regional-plain"
  location      = "europe-west3"
  service_level = "FLEX"
  capacity_gib  = "1024"
  network       = google_compute_network.main.id

  custom_performance_enabled = true
  total_throughput_mibps     = "100"
  total_iops                 = "2000"
  zone                       = "europe-west3-a"
  replica_zone               = "europe-west3-b"
}

resource "google_netapp_storage_pool" "zonal_tiered" {
  name          = "zonal-tiered"
  location      = "europe-west3-a"
  service_level = "FLEX"
  capacity_gib  = "2048"
  network       = google_compute_network.main.id

  custom_performance_enabled = true
  total_throughput_mibps     = "128"
  total_iops                 = "2048"
  allow_auto_tiering         = true
  hot_tier_size_gib          = terraform_data.later.output == "" ? "1024" : "1500"
}

resource "google_netapp_storage_pool" "performance_unstated" {
  name          = "performance-unstated"
  location      = "europe-west3-a"
  service_level = "FLEX"
  capacity_gib  = "1024"
  network       = google_compute_network.main.id

  custom_performance_enabled = true
  total_throughput_mibps     = "64"
}

resource "google_netapp_storage_pool" "not_sold" {
  name          = "not-sold"
  location      = "europe-west10"
  service_level = "PREMIUM"
  capacity_gib  = "2048"
  network       = google_compute_network.main.id
}

resource "google_netapp_storage_pool" "level_later" {
  name          = "level-later"
  location      = "europe-west3"
  service_level = terraform_data.later.output
  capacity_gib  = "2048"
  network       = google_compute_network.main.id
}

resource "google_netapp_backup_vault" "main" {
  name     = "main"
  location = "europe-west3"
}

resource "google_netapp_backup_vault" "far" {
  name              = "far"
  location          = "europe-west3"
  backup_vault_type = "CROSS_REGION"
  backup_region     = "europe-west4"
}

resource "google_netapp_backup_policy" "daily" {
  name                 = "daily"
  location             = "europe-west3"
  daily_backup_limit   = 7
  weekly_backup_limit  = 0
  monthly_backup_limit = 0
  enabled              = true
}

resource "google_netapp_volume" "plain" {
  name         = "plain"
  location     = "europe-west3"
  storage_pool = google_netapp_storage_pool.standard.name
  share_name   = "plain"
  capacity_gib = "500"
  protocols    = ["NFSV3"]
}

resource "google_netapp_volume" "backed_up" {
  name         = "backed-up"
  location     = "europe-west3"
  storage_pool = google_netapp_storage_pool.premium.name
  share_name   = "backed-up"
  capacity_gib = "1000"
  protocols    = ["NFSV3"]

  backup_config {
    backup_policies          = [google_netapp_backup_policy.daily.id]
    backup_vault             = google_netapp_backup_vault.main.id
    scheduled_backup_enabled = true
  }
}

resource "google_netapp_volume" "backed_up_far" {
  name         = "backed-up-far"
  location     = "europe-west3"
  storage_pool = google_netapp_storage_pool.premium.name
  share_name   = "backed-up-far"
  capacity_gib = "300"
  protocols    = ["NFSV3"]

  backup_config {
    backup_policies          = [google_netapp_backup_policy.daily.id]
    backup_vault             = google_netapp_backup_vault.far.id
    scheduled_backup_enabled = true
  }
}

resource "google_netapp_volume" "by_hand" {
  name         = "by-hand"
  location     = "europe-west3-a"
  storage_pool = google_netapp_storage_pool.zonal.name
  share_name   = "by-hand"
  capacity_gib = "200"
  protocols    = ["NFSV3"]

  backup_config {
    backup_vault = google_netapp_backup_vault.main.id
  }
}

resource "google_netapp_backup" "by_hand" {
  name          = "by-hand"
  location      = "europe-west3"
  vault_name    = google_netapp_backup_vault.main.name
  source_volume = google_netapp_volume.by_hand.id
}

resource "google_netapp_volume_snapshot" "plain" {
  name        = "plain"
  location    = google_netapp_volume.plain.location
  volume_name = google_netapp_volume.plain.name
}

resource "google_netapp_volume_replication" "hourly" {
  name                 = "hourly"
  location             = "europe-west4"
  volume_name          = google_netapp_volume.backed_up.name
  replication_schedule = "HOURLY"

  destination_volume_parameters {
    storage_pool = "projects/costroid-example/locations/europe-west4/storagePools/copies"
  }
}

resource "google_netapp_volume_replication" "often" {
  name                 = "often"
  location             = "europe-west4"
  volume_name          = google_netapp_volume.plain.name
  replication_schedule = "EVERY_10_MINUTES"

  destination_volume_parameters {
    storage_pool = "projects/costroid-example/locations/europe-west4/storagePools/copies"
  }
}

resource "google_netapp_volume_replication" "daily_unstated" {
  name                 = "daily-unstated"
  location             = "europe-west4"
  volume_name          = google_netapp_volume.plain.name
  replication_schedule = "DAILY"

  destination_volume_parameters {
    storage_pool = "projects/costroid-example/locations/europe-west4/storagePools/copies"
  }
}

resource "google_netapp_volume_replication" "same_region" {
  name                 = "same-region"
  location             = "europe-west3"
  volume_name          = google_netapp_volume.by_hand.name
  replication_schedule = "HOURLY"

  destination_volume_parameters {
    storage_pool = "projects/costroid-example/locations/europe-west3/storagePools/copies"
  }
}
