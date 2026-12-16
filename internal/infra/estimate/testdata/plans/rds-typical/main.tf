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


resource "aws_subnet" "data" {
  count             = 2
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.${count.index}.0/24"
  availability_zone = ["eu-central-1a", "eu-central-1b"][count.index]
}

resource "aws_db_subnet_group" "data" {
  name       = "data"
  subnet_ids = aws_subnet.data[*].id
}

# Multi-AZ MySQL 8.0 in Extended Support, gp3 striped past 400 GiB, with
# IOPS and throughput above the striped baseline.
resource "aws_db_instance" "orders" {
  engine               = "mysql"
  engine_version       = "8.0.40"
  instance_class       = "db.r7g.large"
  multi_az             = true
  storage_type         = "gp3"
  allocated_storage    = 500
  iops                 = 15000
  storage_throughput   = 600
  db_subnet_group_name = aws_db_subnet_group.data.name
  username             = "app"
  password             = "invented-password"
  skip_final_snapshot  = true
}

# The price list writes this class's usage type cut short. Its gp3 volume
# sits inside the baseline a volume of 400 GiB includes, so it adds no IOPS or
# throughput row.
resource "aws_db_instance" "reports" {
  engine              = "mysql"
  engine_version      = "8.4.3"
  instance_class      = "db.m7i.12xlarge"
  multi_az            = false
  availability_zone   = "eu-central-1a"
  storage_type        = "gp3"
  allocated_storage   = 400
  iops                = 6000
  storage_throughput  = 250
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# PostgreSQL 13 in year 1 of Extended Support, on a burstable class, with
# backups past the free amount.
resource "aws_db_instance" "billing" {
  engine              = "postgres"
  engine_version      = "13.20"
  instance_class      = "db.t4g.medium"
  multi_az            = false
  availability_zone   = "eu-central-1b"
  storage_type        = "io2"
  allocated_storage   = 100
  iops                = 4000
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# PostgreSQL 11 in year 3 of Extended Support.
resource "aws_db_instance" "legacy" {
  engine              = "postgres"
  engine_version      = "11.22"
  instance_class      = "db.m7g.xlarge"
  multi_az            = false
  availability_zone   = "eu-central-1a"
  storage_type        = "gp3"
  allocated_storage   = 100
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# PostgreSQL 14, in standard support until 2027-02-28, that opts out of
# Extended Support: AWS refuses the opt-out for a version past it.
resource "aws_db_instance" "optout" {
  engine                   = "postgres"
  engine_version           = "14.15"
  engine_lifecycle_support = "open-source-rds-extended-support-disabled"
  instance_class           = "db.m7g.large"
  multi_az                 = false
  availability_zone        = "eu-central-1a"
  storage_type             = "gp3"
  allocated_storage        = 50
  username                 = "app"
  password                 = "invented-password"
  skip_final_snapshot      = true
}

# SQL Server Standard, licence included, mirrored on io1.
resource "aws_db_instance" "erp" {
  engine              = "sqlserver-se"
  license_model       = "license-included"
  instance_class      = "db.m6i.xlarge"
  multi_az            = true
  storage_type        = "io1"
  allocated_storage   = 200
  iops                = 3000
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# Oracle SE2 on your own licence, on magnetic storage.
resource "aws_db_instance" "ledger" {
  engine              = "oracle-se2"
  license_model       = "bring-your-own-license"
  instance_class      = "db.m5.large"
  multi_az            = false
  availability_zone   = "eu-central-1a"
  storage_type        = "standard"
  allocated_storage   = 100
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# Db2 Standard with no licence model: Db2's default is bring your own.
resource "aws_db_instance" "warehouse" {
  engine              = "db2-se"
  instance_class      = "db.m6i.large"
  multi_az            = false
  availability_zone   = "eu-central-1a"
  storage_type        = "gp3"
  allocated_storage   = 100
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# Oracle stripes gp3 from 200 GiB: 15,000 IOPS and 600 MiBps on 300 GiB
# are 3,000 IOPS and 100 MiBps above its baseline.
resource "aws_db_instance" "archive" {
  engine              = "oracle-se2"
  license_model       = "bring-your-own-license"
  instance_class      = "db.m5.large"
  multi_az            = false
  availability_zone   = "eu-central-1a"
  storage_type        = "gp3"
  allocated_storage   = 300
  iops                = 15000
  storage_throughput  = 600
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# SQL Server never stripes gp3: 15,000 IOPS and 600 MiBps on 500 GiB are
# 12,000 IOPS and 475 MiBps above its baseline.
resource "aws_db_instance" "intranet" {
  engine              = "sqlserver-se"
  license_model       = "license-included"
  instance_class      = "db.m6i.xlarge"
  multi_az            = false
  availability_zone   = "eu-central-1a"
  storage_type        = "gp3"
  allocated_storage   = 500
  iops                = 15000
  storage_throughput  = 600
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}
