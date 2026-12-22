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

# Advanced mode: each vCPU by the hour, whatever the retention.
resource "aws_db_instance" "advanced" {
  engine                                = "postgres"
  engine_version                        = "17.4"
  instance_class                        = "db.m7g.xlarge"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
  database_insights_mode                = "advanced"
  performance_insights_enabled          = true
  performance_insights_retention_period = 465
}

# Standard mode keeps seven days for free.
resource "aws_db_instance" "week" {
  engine                                = "postgres"
  engine_version                        = "17.4"
  instance_class                        = "db.m7g.large"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
  performance_insights_enabled          = true
  performance_insights_retention_period = 7
}

# One month kept has one rate, and each month after it another.
resource "aws_db_instance" "month" {
  engine                                = "mysql"
  engine_version                        = "8.4"
  instance_class                        = "db.m7g.large"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
  performance_insights_enabled          = true
  performance_insights_retention_period = 31
}

resource "aws_db_instance" "quarter" {
  engine                                = "mariadb"
  engine_version                        = "11.4"
  instance_class                        = "db.m7g.large"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
  performance_insights_enabled          = true
  performance_insights_retention_period = 93
}

resource "aws_db_instance" "two_years" {
  engine                                = "sqlserver-se"
  engine_version                        = "16.00.4185.3.v1"
  instance_class                        = "db.m6i.xlarge"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
  license_model                         = "license-included"
  performance_insights_enabled          = true
  performance_insights_retention_period = 731
}

resource "aws_db_instance" "oracle" {
  engine                                = "oracle-se2"
  engine_version                        = "19.0.0.0.ru-2025-01.rur-2025-01.r1"
  instance_class                        = "db.m5.large"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
  license_model                         = "bring-your-own-license"
  database_insights_mode                = "advanced"
  performance_insights_enabled          = true
  performance_insights_retention_period = 465
}

# The price list states no price for Db2.
resource "aws_db_instance" "db2" {
  engine                                = "db2-se"
  engine_version                        = "11.5.9.0.sb00000000.r1"
  instance_class                        = "db.m6i.large"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
  license_model                         = "bring-your-own-license"
  database_insights_mode                = "advanced"
  performance_insights_enabled          = true
  performance_insights_retention_period = 465
}

# A cluster sets the mode for each of its instances.
resource "aws_rds_cluster" "watched" {
  cluster_identifier                    = "watched"
  engine                                = "aurora-postgresql"
  engine_version                        = "17.4"
  master_username                       = "app"
  master_password                       = "invented-password"
  skip_final_snapshot                   = true
  database_insights_mode                = "advanced"
  performance_insights_enabled          = true
  performance_insights_retention_period = 465
}

resource "aws_rds_cluster_instance" "watched" {
  cluster_identifier = aws_rds_cluster.watched.id
  engine             = aws_rds_cluster.watched.engine
  instance_class     = "db.r7g.4xlarge"
}

resource "aws_rds_cluster_instance" "elastic" {
  cluster_identifier = aws_rds_cluster.watched.id
  engine             = aws_rds_cluster.watched.engine
  instance_class     = "db.serverless"
}

# An instance keeps what it states itself, and else what its cluster does.
resource "aws_rds_cluster" "kept" {
  cluster_identifier                    = "kept"
  engine                                = "aurora-mysql"
  engine_version                        = "8.0.mysql_aurora.3.08.0"
  master_username                       = "app"
  master_password                       = "invented-password"
  skip_final_snapshot                   = true
  performance_insights_enabled          = true
  performance_insights_retention_period = 62
}

resource "aws_rds_cluster_instance" "from_cluster" {
  cluster_identifier = aws_rds_cluster.kept.id
  engine             = aws_rds_cluster.kept.engine
  instance_class     = "db.r7g.large"
}

resource "aws_rds_cluster_instance" "own" {
  cluster_identifier                    = aws_rds_cluster.kept.id
  engine                                = aws_rds_cluster.kept.engine
  instance_class                        = "db.r7g.large"
  performance_insights_enabled          = true
  performance_insights_retention_period = 731
}

resource "aws_rds_cluster_instance" "kept_elastic" {
  cluster_identifier = aws_rds_cluster.kept.id
  engine             = aws_rds_cluster.kept.engine
  instance_class     = "db.serverless"
}

# Each of the three instances of a Multi-AZ DB cluster counts.
resource "aws_rds_cluster" "three" {
  cluster_identifier                    = "three"
  engine                                = "postgres"
  engine_version                        = "17.4"
  master_username                       = "app"
  master_password                       = "invented-password"
  skip_final_snapshot                   = true
  db_cluster_instance_class             = "db.m6gd.large"
  storage_type                          = "io1"
  iops                                  = 3000
  allocated_storage                     = 100
  performance_insights_enabled          = true
  performance_insights_retention_period = 124
}

resource "aws_rds_cluster" "three_advanced" {
  cluster_identifier                    = "three-advanced"
  engine                                = "postgres"
  engine_version                        = "17.4"
  master_username                       = "app"
  master_password                       = "invented-password"
  skip_final_snapshot                   = true
  db_cluster_instance_class             = "db.m6gd.large"
  storage_type                          = "io1"
  iops                                  = 3000
  allocated_storage                     = 100
  database_insights_mode                = "advanced"
  performance_insights_enabled          = true
  performance_insights_retention_period = 465
}
