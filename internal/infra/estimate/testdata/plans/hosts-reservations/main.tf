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

resource "aws_ec2_host" "family" {
  availability_zone = "eu-central-1a"
  instance_family   = "c7g"
}

resource "aws_ec2_host" "type" {
  availability_zone = "eu-central-1b"
  instance_type     = "m7i.large"
}

resource "aws_ec2_host" "mac" {
  availability_zone = "eu-central-1a"
  instance_type     = "mac2-m2.metal"
}

resource "aws_ec2_host" "outpost" {
  availability_zone = "eu-central-1a"
  instance_family   = "m7i"
  outpost_arn       = "arn:aws:outposts:eu-central-1:123456789012:outpost/op-0123456789abcdef0"
}

# No such family is sold.
resource "aws_ec2_host" "none" {
  availability_zone = "eu-central-1a"
  instance_family   = "zz9"
}

# An instance on the host costs nothing by itself.
resource "aws_instance" "on_host" {
  ami           = "ami-0123456789abcdef0"
  instance_type = "m7i.large"
  tenancy       = "host"
  host_id       = aws_ec2_host.type.id
}

resource "aws_ec2_capacity_reservation" "linux" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Linux/UNIX"
  instance_count    = 3
}

# The usage file states how many instances run in it.
resource "aws_ec2_capacity_reservation" "used" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.xlarge"
  instance_platform = "Linux/UNIX"
  instance_count    = 4
}

resource "aws_ec2_capacity_reservation" "overused" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7g.large"
  instance_platform = "Linux/UNIX"
  instance_count    = 2
}

resource "aws_ec2_capacity_reservation" "dedicated" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Linux/UNIX"
  instance_count    = 3
  tenancy           = "dedicated"
}

resource "aws_ec2_capacity_reservation" "windows" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Windows"
  instance_count    = 1
}

resource "aws_ec2_capacity_reservation" "rhel" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Red Hat Enterprise Linux"
  instance_count    = 1
}

resource "aws_ec2_capacity_reservation" "sql" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Linux with SQL Server Standard"
  instance_count    = 1
}

resource "aws_ec2_capacity_reservation" "windows_sql" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Windows with SQL Server Standard"
  instance_count    = 1
}

resource "aws_ec2_capacity_reservation" "rhel_ha_sql" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "RHEL with HA and SQL Server Standard"
  instance_count    = 1
}

resource "aws_ec2_capacity_reservation" "ubuntu" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Ubuntu Pro"
  instance_count    = 1
}

resource "aws_ec2_capacity_reservation" "ends" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Linux/UNIX"
  instance_count    = 1
  end_date          = "2027-01-31T00:00:00Z"
  end_date_type     = "limited"
}

resource "aws_ec2_capacity_reservation" "outpost" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Linux/UNIX"
  instance_count    = 3
  outpost_arn       = "arn:aws:outposts:eu-central-1:123456789012:outpost/op-0123456789abcdef0"
}

# The test prices hold none of these.
resource "aws_ec2_capacity_reservation" "suse" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7g.large"
  instance_platform = "SUSE Linux"
  instance_count    = 3
}

resource "aws_savingsplans_savings_plan" "year" {
  commitment               = "1.5"
  savings_plan_offering_id = "abcdef01-2345-6789-abcd-ef0123456789"
}

resource "aws_ami_copy" "far" {
  name              = "far"
  source_ami_id     = "ami-0123456789abcdef0"
  source_ami_region = "us-east-1"
}

resource "aws_ami_copy" "near" {
  name              = "near"
  source_ami_id     = "ami-0123456789abcdef0"
  source_ami_region = "eu-central-1"
}

resource "aws_ami_from_instance" "app" {
  name               = "app"
  source_instance_id = aws_instance.on_host.id
}

resource "aws_ebs_snapshot_import" "disk" {

  disk_container {
    format = "VHD"

    user_bucket {
      s3_bucket = "disks"
      s3_key    = "disk.vhd"
    }
  }
}

resource "aws_ebs_snapshot_import" "archived" {
  storage_tier = "archive"

  disk_container {
    format = "VHD"

    user_bucket {
      s3_bucket = "disks"
      s3_key    = "disk.vhd"
    }
  }
}

resource "aws_ebs_fast_snapshot_restore" "disk" {
  availability_zone = "eu-central-1a"
  snapshot_id       = aws_ebs_snapshot_import.disk.id
}

resource "aws_ebs_volume" "fast" {
  availability_zone = "eu-central-1a"
  size              = 500
  type              = "gp3"
  iops              = 6000
  throughput        = 250
}

resource "aws_ebs_volume" "plain" {
  availability_zone = "eu-central-1a"
  size              = 40
}

# It states nothing, so it is as its source is.
resource "aws_ebs_volume_copy" "same" {
  source_volume_id = aws_ebs_volume.fast.id
}

resource "aws_ebs_volume_copy" "plain" {
  source_volume_id = aws_ebs_volume.plain.id
}

resource "aws_ebs_volume_copy" "io2" {
  source_volume_id = aws_ebs_volume.fast.id
  volume_type      = "io2"
  size             = 800
  iops             = 70000
}

resource "aws_ebs_volume_copy" "io1" {
  source_volume_id = aws_ebs_volume.plain.id
  volume_type      = "io1"
  iops             = 1000
}

resource "aws_ebs_volume_copy" "magnetic" {
  source_volume_id = aws_ebs_volume.plain.id
  volume_type      = "standard"
}

resource "aws_ebs_volume_copy" "elsewhere" {
  source_volume_id = "vol-0123456789abcdef0"
  volume_type      = "gp3"
  size             = 10
  iops             = 3000
  throughput       = 125
}

resource "aws_ec2_transit_gateway_peering_attachment_accepter" "far" {
  transit_gateway_attachment_id = "tgw-attach-0123456789abcdef0"
}

resource "aws_ec2_traffic_mirror_session" "app" {
  network_interface_id     = "eni-0123456789abcdef0"
  session_number           = 1
  traffic_mirror_filter_id = "tmf-0123456789abcdef0"
  traffic_mirror_target_id = "tmt-0123456789abcdef0"
}

resource "aws_ec2_network_insights_analysis" "once" {
  network_insights_path_id = "nip-0123456789abcdef0"
}

resource "aws_ec2_network_insights_analysis" "often" {
  network_insights_path_id = "nip-0123456789abcdef0"
}

resource "aws_ec2_network_insights_access_scope" "internet" {
  match_paths {
    source {
      resource_statement {
        resource_types = ["AWS::EC2::InternetGateway"]
      }
    }
  }
}
