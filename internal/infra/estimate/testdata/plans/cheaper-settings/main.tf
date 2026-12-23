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

# Two databases on classes that have the same size on Graviton.
resource "aws_db_instance" "stock" {
  engine              = "postgres"
  engine_version      = "16.4"
  instance_class      = "db.m5.large"
  multi_az            = true
  storage_type        = "gp3"
  allocated_storage   = 50
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster" "shop" {
  engine              = "aurora-postgresql"
  engine_version      = "16.4"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster_instance" "shop" {
  cluster_identifier = aws_rds_cluster.shop.id
  engine             = aws_rds_cluster.shop.engine
  engine_version     = aws_rds_cluster.shop.engine_version
  instance_class     = "db.r5.large"
}
