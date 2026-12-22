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
provider "aws" {
  alias                       = "us"
  region                      = "us-east-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

resource "aws_efs_file_system" "shared" {
  creation_token = "shared"
}

# A new replica in another Region.
resource "aws_efs_replication_configuration" "abroad" {
  source_file_system_id = aws_efs_file_system.shared.id

  destination {
    region = "us-east-1"
  }
}

resource "aws_efs_file_system" "elastic" {
  creation_token  = "elastic"
  throughput_mode = "elastic"
}

# A new replica in one zone, whose Region the zone names.
resource "aws_efs_replication_configuration" "one_zone" {
  source_file_system_id = aws_efs_file_system.elastic.id

  destination {
    availability_zone_name = "us-east-1b"
  }
}

resource "aws_efs_file_system" "fast" {
  creation_token                  = "fast"
  throughput_mode                 = "provisioned"
  provisioned_throughput_in_mibps = 20
}

# A new replica in the same Region.
resource "aws_efs_replication_configuration" "near" {
  source_file_system_id = aws_efs_file_system.fast.id

  destination {
    region = "eu-central-1"
  }
}

resource "aws_efs_file_system" "media" {
  creation_token = "media"
}

# The replica is a file system of the plan, which takes its own storage.
resource "aws_efs_file_system" "replica" {
  provider       = aws.us
  creation_token = "replica"

  protection {
    replication_overwrite = "DISABLED"
  }
}

resource "aws_efs_replication_configuration" "own" {
  source_file_system_id = aws_efs_file_system.media.id

  destination {
    file_system_id = aws_efs_file_system.replica.id
    region         = "us-east-1"
  }
}

resource "aws_fsx_windows_file_system" "office" {
  active_directory_id = "d-0123456789"
  deployment_type     = "MULTI_AZ_1"
  storage_capacity    = 300
  throughput_capacity = 32
  preferred_subnet_id = "subnet-0000000000000000a"
  subnet_ids          = ["subnet-0000000000000000a", "subnet-0000000000000000b"]
}

resource "aws_fsx_backup" "office" {
  file_system_id = aws_fsx_windows_file_system.office.id
}

resource "aws_fsx_windows_file_system" "branch" {
  active_directory_id = "d-0123456789"
  storage_capacity    = 100
  throughput_capacity = 16
  subnet_ids          = ["subnet-0000000000000000a"]
}

resource "aws_fsx_backup" "branch" {
  file_system_id = aws_fsx_windows_file_system.branch.id
}

resource "aws_fsx_lustre_file_system" "training" {
  deployment_type             = "PERSISTENT_2"
  storage_capacity            = 1200
  per_unit_storage_throughput = 125
  subnet_ids                  = ["subnet-0000000000000000a"]
}

resource "aws_fsx_backup" "training" {
  file_system_id = aws_fsx_lustre_file_system.training.id
}

resource "aws_fsx_openzfs_file_system" "home" {
  deployment_type     = "MULTI_AZ_1"
  storage_capacity    = 128
  throughput_capacity = 160
  preferred_subnet_id = "subnet-0000000000000000a"
  subnet_ids          = ["subnet-0000000000000000a", "subnet-0000000000000000b"]
}

resource "aws_fsx_backup" "home" {
  file_system_id = aws_fsx_openzfs_file_system.home.id
}

resource "aws_fsx_openzfs_file_system" "build" {
  deployment_type     = "SINGLE_AZ_1"
  storage_capacity    = 64
  throughput_capacity = 64
  subnet_ids          = ["subnet-0000000000000000a"]
}

resource "aws_fsx_backup" "build" {
  file_system_id = aws_fsx_openzfs_file_system.build.id
}

resource "aws_fsx_backup" "volume" {
  volume_id = "fsvol-0123456789abcdef0"
}

# An existing replica that the plan does not hold.
resource "aws_efs_replication_configuration" "existing" {
  source_file_system_id = "fs-0123456789abcdef0"

  destination {
    file_system_id = "fs-0123456789abcdef1"
    region         = "us-east-1"
  }
}
