terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "6.75.0" }
  }
}

provider "aws" {
  region                      = "eu-central-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

# Its data moves to Infrequent Access and Archive.
resource "aws_efs_file_system" "shared" {
  creation_token  = "shared"
  throughput_mode = "elastic"

  lifecycle_policy {
    transition_to_ia = "AFTER_30_DAYS"
  }

  lifecycle_policy {
    transition_to_archive = "AFTER_90_DAYS"
  }
}

resource "aws_efs_backup_policy" "shared" {
  file_system_id = aws_efs_file_system.shared.id

  backup_policy {
    status = "ENABLED"
  }
}

resource "aws_efs_mount_target" "shared" {
  file_system_id = aws_efs_file_system.shared.id
  subnet_id      = "subnet-0a"
}

# 512 GiB includes 25 MiB/s of the 100.
resource "aws_efs_file_system" "builds" {
  creation_token                  = "builds"
  throughput_mode                 = "provisioned"
  provisioned_throughput_in_mibps = 100

  lifecycle_policy {
    transition_to_ia = "AFTER_7_DAYS"
  }
}

# 10 TiB includes more than it provisions.
resource "aws_efs_file_system" "archive" {
  creation_token                  = "archive"
  throughput_mode                 = "provisioned"
  provisioned_throughput_in_mibps = 100
}

resource "aws_efs_file_system" "zonal" {
  creation_token         = "zonal"
  availability_zone_name = "eu-central-1a"

  lifecycle_policy {
    transition_to_ia = "AFTER_30_DAYS"
  }
}

# 2,000 GB include 6,000 IOPS.
resource "aws_fsx_windows_file_system" "office" {
  subnet_ids          = ["subnet-0a", "subnet-0b"]
  preferred_subnet_id = "subnet-0a"
  deployment_type     = "MULTI_AZ_1"
  storage_capacity    = 2000
  throughput_capacity = 64

  disk_iops_configuration {
    mode = "USER_PROVISIONED"
    iops = 8000
  }

  self_managed_active_directory {
    domain_name = "corp.example.com"
    dns_ips     = ["10.0.0.10"]
    username    = "joiner"
    password    = "invented"
  }
}

resource "aws_fsx_windows_file_system" "single" {
  subnet_ids          = ["subnet-0a"]
  deployment_type     = "SINGLE_AZ_2"
  storage_capacity    = 500
  throughput_capacity = 32

  disk_iops_configuration {
    mode = "USER_PROVISIONED"
    iops = 1501
  }

  self_managed_active_directory {
    domain_name = "corp.example.com"
    dns_ips     = ["10.0.0.10"]
    username    = "joiner"
    password    = "invented"
  }
}

resource "aws_fsx_windows_file_system" "disks" {
  subnet_ids                      = ["subnet-0a"]
  deployment_type                 = "SINGLE_AZ_2"
  storage_type                    = "HDD"
  storage_capacity                = 2000
  throughput_capacity             = 16
  automatic_backup_retention_days = 0

  self_managed_active_directory {
    domain_name = "corp.example.com"
    dns_ips     = ["10.0.0.10"]
    username    = "joiner"
    password    = "invented"
  }
}

resource "aws_fsx_windows_file_system" "disks_two" {
  subnet_ids                      = ["subnet-0a", "subnet-0b"]
  preferred_subnet_id             = "subnet-0a"
  deployment_type                 = "MULTI_AZ_1"
  storage_type                    = "HDD"
  storage_capacity                = 3000
  throughput_capacity             = 32
  automatic_backup_retention_days = 0

  self_managed_active_directory {
    domain_name = "corp.example.com"
    dns_ips     = ["10.0.0.10"]
    username    = "joiner"
    password    = "invented"
  }
}

resource "aws_fsx_ontap_file_system" "volumes" {
  subnet_ids          = ["subnet-0a", "subnet-0b"]
  preferred_subnet_id = "subnet-0a"
  storage_capacity    = 1024
  throughput_capacity = 512
  deployment_type     = "MULTI_AZ_1"

  disk_iops_configuration {
    mode = "USER_PROVISIONED"
    iops = 4000
  }
}

# Two pairs of servers with 1,536 MBps each.
resource "aws_fsx_ontap_file_system" "pairs" {
  subnet_ids                      = ["subnet-0a"]
  storage_capacity                = 4096
  throughput_capacity_per_ha_pair = 1536
  ha_pairs                        = 2
  deployment_type                 = "SINGLE_AZ_2"
  preferred_subnet_id             = "subnet-0a"
  automatic_backup_retention_days = 0
}

resource "aws_fsx_ontap_file_system" "newer" {
  subnet_ids                      = ["subnet-0a", "subnet-0b"]
  preferred_subnet_id             = "subnet-0a"
  storage_capacity                = 2048
  throughput_capacity_per_ha_pair = 384
  deployment_type                 = "MULTI_AZ_2"
  automatic_backup_retention_days = 0
}

resource "aws_fsx_ontap_file_system" "older" {
  subnet_ids                      = ["subnet-0a"]
  storage_capacity                = 1024
  throughput_capacity             = 256
  deployment_type                 = "SINGLE_AZ_1"
  preferred_subnet_id             = "subnet-0a"
  automatic_backup_retention_days = 0

  disk_iops_configuration {
    mode = "USER_PROVISIONED"
    iops = 3073
  }
}

resource "aws_fsx_openzfs_file_system" "one" {
  subnet_ids                      = ["subnet-0a"]
  storage_capacity                = 128
  throughput_capacity             = 64
  deployment_type                 = "SINGLE_AZ_1"
  automatic_backup_retention_days = 7
}

resource "aws_fsx_openzfs_file_system" "two" {
  subnet_ids                      = ["subnet-0a"]
  storage_capacity                = 256
  throughput_capacity             = 160
  deployment_type                 = "SINGLE_AZ_2"
  automatic_backup_retention_days = 0

  disk_iops_configuration {
    mode = "USER_PROVISIONED"
    iops = 1000
  }
}

resource "aws_fsx_openzfs_file_system" "pair" {
  subnet_ids                      = ["subnet-0a"]
  storage_capacity                = 256
  throughput_capacity             = 128
  deployment_type                 = "SINGLE_AZ_HA_1"
  automatic_backup_retention_days = 0
}

resource "aws_fsx_openzfs_file_system" "pair_two" {
  subnet_ids                      = ["subnet-0a"]
  storage_capacity                = 256
  throughput_capacity             = 320
  deployment_type                 = "SINGLE_AZ_HA_2"
  automatic_backup_retention_days = 0

  disk_iops_configuration {
    mode = "USER_PROVISIONED"
    iops = 769
  }
}

resource "aws_fsx_openzfs_file_system" "zones" {
  subnet_ids                      = ["subnet-0a", "subnet-0b"]
  preferred_subnet_id             = "subnet-0a"
  storage_capacity                = 512
  throughput_capacity             = 160
  deployment_type                 = "MULTI_AZ_1"
  automatic_backup_retention_days = 7

  disk_iops_configuration {
    mode = "USER_PROVISIONED"
    iops = 2000
  }
}

resource "aws_fsx_openzfs_file_system" "tiering" {
  subnet_ids          = ["subnet-0a", "subnet-0b"]
  preferred_subnet_id = "subnet-0a"
  storage_type        = "INTELLIGENT_TIERING"
  throughput_capacity = 1280
  deployment_type     = "MULTI_AZ_1"

  read_cache_configuration {
    sizing_mode = "USER_PROVISIONED"
    size        = 500
  }
}

resource "aws_fsx_lustre_file_system" "scratch" {
  subnet_ids       = ["subnet-0a"]
  deployment_type  = "SCRATCH_2"
  storage_capacity = 2400
}

resource "aws_fsx_lustre_file_system" "first" {
  subnet_ids                      = ["subnet-0a"]
  deployment_type                 = "PERSISTENT_1"
  storage_capacity                = 1200
  per_unit_storage_throughput     = 50
  automatic_backup_retention_days = 7
}

resource "aws_fsx_lustre_file_system" "disks" {
  subnet_ids                  = ["subnet-0a"]
  deployment_type             = "PERSISTENT_1"
  storage_type                = "HDD"
  storage_capacity            = 6000
  per_unit_storage_throughput = 12
  drive_cache_type            = "READ"
}

resource "aws_fsx_lustre_file_system" "disks_only" {
  subnet_ids                  = ["subnet-0a"]
  deployment_type             = "PERSISTENT_1"
  storage_type                = "HDD"
  storage_capacity            = 1800
  per_unit_storage_throughput = 40
  drive_cache_type            = "NONE"
}

resource "aws_fsx_lustre_file_system" "training" {
  subnet_ids                  = ["subnet-0a"]
  deployment_type             = "PERSISTENT_2"
  storage_capacity            = 2400
  per_unit_storage_throughput = 250

  metadata_configuration {
    mode = "USER_PROVISIONED"
    iops = 6000
  }
}

resource "aws_fsx_lustre_file_system" "models" {
  subnet_ids                  = ["subnet-0a"]
  deployment_type             = "PERSISTENT_2"
  storage_capacity            = 4800
  per_unit_storage_throughput = 125

  metadata_configuration {
    mode = "AUTOMATIC"
  }
}

resource "aws_fsx_lustre_file_system" "tiering" {
  subnet_ids          = ["subnet-0a"]
  deployment_type     = "PERSISTENT_2"
  storage_type        = "INTELLIGENT_TIERING"
  throughput_capacity = 4000

  metadata_configuration {
    mode = "AUTOMATIC"
  }

  data_read_cache_configuration {
    sizing_mode = "USER_PROVISIONED"
    size        = 1000
  }
}
