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

# gp3 is the cheaper one for data, scratch and the root of web, and with the
# throughput of gp2 not for middle.
resource "aws_ebs_volume" "data" {
  for_each          = toset(["a", "b"])
  availability_zone = "eu-central-1a"
  type              = "gp2"
  size              = 1200
}

resource "aws_ebs_volume" "scratch" {
  availability_zone = "eu-central-1a"
  type              = "gp2"
  size              = 100
}

resource "aws_ebs_volume" "middle" {
  availability_zone = "eu-central-1a"
  type              = "gp2"
  size              = 171
}

# A volume with no type gets gp2.
resource "aws_ebs_volume" "plain" {
  availability_zone = "eu-central-1a"
  size              = 60
}

# io2 costs less than io1 past 32,000 IOPS, and the same up to there.
resource "aws_ebs_volume" "ledger" {
  availability_zone = "eu-central-1a"
  type              = "io1"
  size              = 800
  iops              = 40000
}

resource "aws_ebs_volume" "journal" {
  availability_zone = "eu-central-1a"
  type              = "io1"
  size              = 800
  iops              = 32000
}

resource "aws_instance" "web" {
  ami               = "ami-00000000000000000"
  instance_type     = "m4.large"
  availability_zone = "eu-central-1a"

  root_block_device {
    volume_type = "gp2"
    volume_size = 100
  }
}

resource "aws_instance" "index" {
  ami               = "ami-00000000000000000"
  instance_type     = "i2.xlarge"
  availability_zone = "eu-central-1a"

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

resource "aws_elasticache_cluster" "session" {
  cluster_id      = "session"
  engine          = "redis"
  engine_version  = "5.0.6"
  node_type       = "cache.m6g.large"
  num_cache_nodes = 1
}

resource "aws_elasticache_serverless_cache" "pages" {
  name                 = "pages"
  engine               = "redis"
  major_engine_version = "7"
}

resource "aws_memorydb_cluster" "profiles" {
  name           = "profiles"
  acl_name       = "open-access"
  engine         = "redis"
  engine_version = "7.1"
  node_type      = "db.r7g.large"
}
