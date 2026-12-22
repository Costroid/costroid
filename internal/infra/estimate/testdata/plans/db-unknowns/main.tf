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

# Values that only the apply tells.
resource "terraform_data" "later" {
  input = "later"
}

resource "terraform_data" "days" {
  input = 93
}

resource "terraform_data" "switch" {
  input = true
}

variable "cluster" {
  type    = string
  default = "split"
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

resource "aws_db_proxy" "later" {
  name           = "later"
  engine_family  = terraform_data.later.output
  role_arn       = "arn:aws:iam::123456789012:role/proxy"
  vpc_subnet_ids = [aws_subnet.a.id, aws_subnet.b.id]

  auth {
    auth_scheme = "SECRETS"
    secret_arn  = "arn:aws:secretsmanager:eu-central-1:123456789012:secret:app-AbCdEf"
  }
}

resource "aws_db_proxy_default_target_group" "later" {
  db_proxy_name = aws_db_proxy.later.name
}

# The class of one instance of the cluster is not known.
resource "aws_rds_cluster" "app" {
  cluster_identifier  = "app"
  engine              = "aurora-mysql"
  engine_version      = "8.0.mysql_aurora.3.08.0"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster_instance" "writer" {
  cluster_identifier = aws_rds_cluster.app.id
  engine             = aws_rds_cluster.app.engine
  instance_class     = "db.r7g.large"
}

resource "aws_rds_cluster_instance" "reader" {
  cluster_identifier = aws_rds_cluster.app.id
  engine             = aws_rds_cluster.app.engine
  instance_class     = terraform_data.later.output
}

resource "aws_db_proxy_target" "app" {
  db_proxy_name         = aws_db_proxy.mysql.name
  target_group_name     = aws_db_proxy_default_target_group.mysql.name
  db_cluster_identifier = aws_rds_cluster.app.cluster_identifier
}

# An instance names its cluster in a way the plan does not resolve.
resource "aws_rds_cluster" "split" {
  cluster_identifier  = "split"
  engine              = "aurora-postgresql"
  engine_version      = "17.4"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster_instance" "split" {
  cluster_identifier = var.cluster
  engine             = aws_rds_cluster.split.engine
  instance_class     = "db.r7g.large"
}

resource "aws_db_proxy_target" "split" {
  db_proxy_name         = aws_db_proxy.mysql.name
  target_group_name     = aws_db_proxy_default_target_group.mysql.name
  db_cluster_identifier = aws_rds_cluster.split.cluster_identifier
}

# The engine and the class of an instance.
resource "aws_db_instance" "engine" {
  engine              = terraform_data.later.output
  engine_version      = "8.4"
  instance_class      = "db.m7g.large"
  storage_type        = "gp3"
  allocated_storage   = 20
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_db_proxy_target" "engine" {
  db_proxy_name          = aws_db_proxy.mysql.name
  target_group_name      = aws_db_proxy_default_target_group.mysql.name
  db_instance_identifier = aws_db_instance.engine.identifier
}

resource "aws_db_instance" "class" {
  engine              = "mysql"
  engine_version      = "8.4"
  instance_class      = terraform_data.later.output
  storage_type        = "gp3"
  allocated_storage   = 20
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_db_proxy_target" "class" {
  db_proxy_name          = aws_db_proxy.mysql.name
  target_group_name      = aws_db_proxy_default_target_group.mysql.name
  db_instance_identifier = aws_db_instance.class.identifier
}

# Which database, and which kind of engine.
resource "aws_db_proxy_target" "database" {
  db_proxy_name          = aws_db_proxy.mysql.name
  target_group_name      = aws_db_proxy_default_target_group.mysql.name
  db_instance_identifier = terraform_data.later.output
}

resource "aws_db_proxy_target" "family" {
  db_proxy_name          = aws_db_proxy.later.name
  target_group_name      = aws_db_proxy_default_target_group.later.name
  db_instance_identifier = "old"
}

resource "aws_db_proxy_endpoint" "later" {
  db_proxy_name          = aws_db_proxy.mysql.name
  db_proxy_endpoint_name = "later"
  vpc_subnet_ids         = [terraform_data.later.output]
}

# How long Performance Insights keeps, whether it is on, and the mode.
resource "aws_db_instance" "days" {
  engine                                = "postgres"
  engine_version                        = "17.4"
  instance_class                        = "db.m7g.large"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
  performance_insights_enabled          = true
  performance_insights_retention_period = terraform_data.days.output
}

resource "aws_db_instance" "switch" {
  engine                                = "postgres"
  engine_version                        = "17.4"
  instance_class                        = "db.m7g.large"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
  performance_insights_enabled          = terraform_data.switch.output
  performance_insights_retention_period = 93
}

resource "aws_db_instance" "mode" {
  engine                                = "postgres"
  engine_version                        = "17.4"
  instance_class                        = "db.m7g.large"
  storage_type                          = "gp3"
  allocated_storage                     = 20
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
  database_insights_mode                = terraform_data.later.output
  performance_insights_enabled          = true
  performance_insights_retention_period = 465
}

resource "aws_rds_cluster" "mode" {
  cluster_identifier                    = "mode"
  engine                                = "aurora-mysql"
  engine_version                        = "8.0.mysql_aurora.3.08.0"
  master_username                       = "app"
  master_password                       = "invented-password"
  skip_final_snapshot                   = true
  database_insights_mode                = terraform_data.later.output
  performance_insights_enabled          = true
  performance_insights_retention_period = 465
}

resource "aws_rds_cluster_instance" "mode" {
  cluster_identifier = aws_rds_cluster.mode.id
  engine             = aws_rds_cluster.mode.engine
  instance_class     = "db.r7g.large"
}

resource "aws_rds_cluster_instance" "days" {
  cluster_identifier                    = aws_rds_cluster.mode.id
  engine                                = aws_rds_cluster.mode.engine
  instance_class                        = "db.r7g.large"
  performance_insights_enabled          = true
  performance_insights_retention_period = terraform_data.days.output
}

# An instance of a cluster that the plan does not hold keeps what it states.
resource "aws_rds_cluster_instance" "alone" {
  cluster_identifier                    = "alone"
  engine                                = "aurora-mysql"
  instance_class                        = "db.r7g.large"
  performance_insights_enabled          = true
  performance_insights_retention_period = 62
}

# Snapshots with no storage stated, and one whose Region is not known.
resource "aws_db_snapshot" "unstated" {
  db_instance_identifier = "old"
  db_snapshot_identifier = "unstated"
}

resource "aws_db_snapshot_copy" "later" {
  source_db_snapshot_identifier = "arn:aws:rds:eu-central-1:123456789012:snapshot:old"
  target_db_snapshot_identifier = "later"
  destination_region            = terraform_data.later.output
}

resource "aws_db_cluster_snapshot" "engine" {
  db_cluster_identifier          = aws_rds_cluster.engine.id
  db_cluster_snapshot_identifier = "engine"
}

resource "aws_rds_cluster" "engine" {
  cluster_identifier  = "engine"
  engine              = terraform_data.later.output
  engine_version      = "8.0.mysql_aurora.3.08.0"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_export_task" "later" {
  export_task_identifier = "later"
  source_arn             = terraform_data.later.output
  s3_bucket_name         = "exports"
  iam_role_arn           = "arn:aws:iam::123456789012:role/export"
  kms_key_id             = "arn:aws:kms:eu-central-1:123456789012:key/0f0f0f0f-0000-4000-8000-000000000000"
}

resource "aws_memorydb_cluster" "later" {
  acl_name  = "open-access"
  name      = "later"
  node_type = "db.r7g.large"
  engine    = terraform_data.later.output
}

resource "aws_memorydb_snapshot" "later" {
  cluster_name = aws_memorydb_cluster.later.name
  name         = "later"
}

resource "aws_redshift_cluster" "later" {
  cluster_identifier  = "later"
  node_type           = terraform_data.later.output
  master_username     = "app"
  master_password     = "Invented-password1"
  skip_final_snapshot = true
}

resource "aws_redshift_cluster_snapshot" "later" {
  cluster_identifier  = aws_redshift_cluster.later.cluster_identifier
  snapshot_identifier = "later"
}

resource "aws_redshift_snapshot_copy" "later" {
  cluster_identifier = "large"
  destination_region = terraform_data.later.output
}
