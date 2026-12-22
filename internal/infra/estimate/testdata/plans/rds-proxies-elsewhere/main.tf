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

resource "aws_vpc" "main" {
  cidr_block = "10.0.0.0/16"
}

resource "aws_subnet" "a" {
  vpc_id            = aws_vpc.main.id
  cidr_block        = "10.0.1.0/24"
  availability_zone = "eu-central-1a"
}

resource "aws_subnet" "b" {
  vpc_id            = aws_vpc.main.id
  cidr_block        = "10.0.2.0/24"
  availability_zone = "eu-central-1b"
}

resource "aws_db_proxy" "mysql" {
  name           = "mysql"
  engine_family  = "MYSQL"
  role_arn       = "arn:aws:iam::123456789012:role/proxy"
  vpc_subnet_ids = [aws_subnet.a.id, aws_subnet.b.id]

  auth {
    auth_scheme = "SECRETS"
    secret_arn  = "arn:aws:secretsmanager:eu-central-1:123456789012:secret:app-AbCdEf"
  }
}

resource "aws_db_proxy_default_target_group" "mysql" {
  db_proxy_name = aws_db_proxy.mysql.name
}

resource "aws_db_proxy" "postgres" {
  name           = "postgres"
  engine_family  = "POSTGRESQL"
  role_arn       = "arn:aws:iam::123456789012:role/proxy"
  vpc_subnet_ids = [aws_subnet.a.id, aws_subnet.b.id]

  auth {
    auth_scheme = "SECRETS"
    secret_arn  = "arn:aws:secretsmanager:eu-central-1:123456789012:secret:app-AbCdEf"
  }
}

resource "aws_db_proxy_default_target_group" "postgres" {
  db_proxy_name = aws_db_proxy.postgres.name
}

resource "aws_db_proxy" "sqlserver" {
  name           = "sqlserver"
  engine_family  = "SQLSERVER"
  role_arn       = "arn:aws:iam::123456789012:role/proxy"
  vpc_subnet_ids = [aws_subnet.a.id, aws_subnet.b.id]

  auth {
    auth_scheme = "SECRETS"
    secret_arn  = "arn:aws:secretsmanager:eu-central-1:123456789012:secret:app-AbCdEf"
  }
}

resource "aws_db_proxy_default_target_group" "sqlserver" {
  db_proxy_name = aws_db_proxy.sqlserver.name
}

# Databases that the plan does not hold: the usage file states their size.
resource "aws_db_proxy_target" "old" {
  db_proxy_name     = aws_db_proxy.mysql.name
  target_group_name = aws_db_proxy_default_target_group.mysql.name
  db_instance_identifier = "old"
}

resource "aws_db_proxy_target" "old_cluster" {
  db_proxy_name     = aws_db_proxy.postgres.name
  target_group_name = aws_db_proxy_default_target_group.postgres.name
  db_cluster_identifier = "old-cluster"
}

resource "aws_db_proxy_target" "old_mysql_cluster" {
  db_proxy_name     = aws_db_proxy.mysql.name
  target_group_name = aws_db_proxy_default_target_group.mysql.name
  db_cluster_identifier = "old-mysql-cluster"
}

resource "aws_db_proxy_target" "reports" {
  db_proxy_name     = aws_db_proxy.sqlserver.name
  target_group_name = aws_db_proxy_default_target_group.sqlserver.name
  db_instance_identifier = "reports"
}

# Nothing states the size of this one.
resource "aws_db_proxy_target" "unstated" {
  db_proxy_name     = aws_db_proxy.postgres.name
  target_group_name = aws_db_proxy_default_target_group.postgres.name
  db_instance_identifier = "unstated"
}

# A Multi-AZ DB cluster, whose instances the usage file counts.
resource "aws_rds_cluster" "three" {
  cluster_identifier  = "three"
  engine              = "mysql"
  engine_version      = "8.4"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
  db_cluster_instance_class = "db.m6gd.large"
  storage_type = "gp3"
  allocated_storage = 100
}

resource "aws_db_proxy_target" "three" {
  db_proxy_name     = aws_db_proxy.mysql.name
  target_group_name = aws_db_proxy_default_target_group.mysql.name
  db_cluster_identifier = aws_rds_cluster.three.cluster_identifier
}

# A cluster of Serverless v2 instances alone, with its capacity stated.
resource "aws_rds_cluster" "elastic" {
  cluster_identifier  = "elastic"
  engine              = "aurora-mysql"
  engine_version      = "8.0.mysql_aurora.3.08.0"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster_instance" "elastic" {
  cluster_identifier = aws_rds_cluster.elastic.id
  engine             = aws_rds_cluster.elastic.engine
  instance_class     = "db.serverless"
}

resource "aws_db_proxy_target" "elastic" {
  db_proxy_name     = aws_db_proxy.mysql.name
  target_group_name = aws_db_proxy_default_target_group.mysql.name
  db_cluster_identifier = aws_rds_cluster.elastic.cluster_identifier
}

# A stated size takes the place of the one in the plan.
resource "aws_db_instance" "orders" {
  engine              = "mysql"
  engine_version      = "8.4"
  instance_class      = "db.m7g.large"
  storage_type        = "gp3"
  allocated_storage   = 20
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_db_proxy_target" "orders" {
  db_proxy_name     = aws_db_proxy.mysql.name
  target_group_name = aws_db_proxy_default_target_group.mysql.name
  db_instance_identifier = aws_db_instance.orders.identifier
}
