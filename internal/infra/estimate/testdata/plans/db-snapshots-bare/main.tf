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

# The storage of each snapshot comes from the usage file.

resource "aws_db_instance" "orders" {
  engine              = "postgres"
  engine_version      = "17.4"
  instance_class      = "db.m7g.large"
  storage_type        = "gp3"
  allocated_storage   = 20
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_db_snapshot" "before_upgrade" {
  db_instance_identifier = aws_db_instance.orders.identifier
  db_snapshot_identifier = "before_upgrade"
}

resource "aws_db_snapshot_copy" "kept" {
  source_db_snapshot_identifier = aws_db_snapshot.before_upgrade.db_snapshot_arn
  target_db_snapshot_identifier = "kept"
}

resource "aws_db_snapshot_copy" "far" {
  source_db_snapshot_identifier = aws_db_snapshot.before_upgrade.db_snapshot_arn
  target_db_snapshot_identifier = "far"
  destination_region            = "us-east-1"
}

# Backups copied on their own to another Region, where they are billed.
resource "aws_db_instance_automated_backups_replication" "orders" {
  provider               = aws.us
  source_db_instance_arn = aws_db_instance.orders.arn
  retention_period       = 14
}

resource "aws_rds_cluster" "app" {
  cluster_identifier  = "app"
  engine              = "aurora-postgresql"
  engine_version      = "17.4"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_db_cluster_snapshot" "app" {
  db_cluster_identifier          = aws_rds_cluster.app.id
  db_cluster_snapshot_identifier = "app"
}

resource "aws_db_cluster_snapshot" "three" {
  db_cluster_identifier          = aws_rds_cluster.three.id
  db_cluster_snapshot_identifier = "three"
}

resource "aws_rds_cluster" "three" {
  cluster_identifier        = "three"
  engine                    = "postgres"
  engine_version            = "17.4"
  master_username           = "app"
  master_password           = "invented-password"
  skip_final_snapshot       = true
  db_cluster_instance_class = "db.m6gd.large"
  storage_type              = "io1"
  iops                      = 3000
  allocated_storage         = 100
}

resource "aws_rds_cluster_snapshot_copy" "kept" {
  source_db_cluster_snapshot_identifier = aws_db_cluster_snapshot.app.db_cluster_snapshot_arn
  target_db_cluster_snapshot_identifier = "kept"
}

resource "aws_rds_cluster_snapshot_copy" "far" {
  source_db_cluster_snapshot_identifier = aws_db_cluster_snapshot.app.db_cluster_snapshot_arn
  target_db_cluster_snapshot_identifier = "far"
  destination_region                    = "us-east-1"
}

resource "aws_rds_export_task" "orders" {
  export_task_identifier = "orders"
  source_arn             = aws_db_snapshot.before_upgrade.db_snapshot_arn
  s3_bucket_name         = "exports"
  iam_role_arn           = "arn:aws:iam::123456789012:role/export"
  kms_key_id             = "arn:aws:kms:eu-central-1:123456789012:key/0f0f0f0f-0000-4000-8000-000000000000"
}

resource "aws_rds_export_task" "app" {
  export_task_identifier = "app"
  source_arn             = aws_db_cluster_snapshot.app.db_cluster_snapshot_arn
  s3_bucket_name         = "exports"
  iam_role_arn           = "arn:aws:iam::123456789012:role/export"
  kms_key_id             = "arn:aws:kms:eu-central-1:123456789012:key/0f0f0f0f-0000-4000-8000-000000000000"
}

resource "aws_rds_export_task" "old_cluster" {
  export_task_identifier = "old_cluster"
  source_arn             = "arn:aws:rds:eu-central-1:123456789012:cluster-snapshot:old"
  s3_bucket_name         = "exports"
  iam_role_arn           = "arn:aws:iam::123456789012:role/export"
  kms_key_id             = "arn:aws:kms:eu-central-1:123456789012:key/0f0f0f0f-0000-4000-8000-000000000000"
}

resource "aws_docdb_cluster_snapshot" "documents" {
  db_cluster_identifier          = "documents"
  db_cluster_snapshot_identifier = "documents"
}

resource "aws_neptune_cluster_snapshot" "graph" {
  db_cluster_identifier          = "graph"
  db_cluster_snapshot_identifier = "graph"
}

resource "aws_memorydb_cluster" "sessions" {
  acl_name   = "open-access"
  name       = "sessions"
  node_type  = "db.r7g.large"
  engine     = "valkey"
  num_shards = 1
}

resource "aws_memorydb_snapshot" "sessions" {
  cluster_name = aws_memorydb_cluster.sessions.name
  name         = "sessions"
}

# A cluster the plan does not hold is read as one of Redis.
resource "aws_memorydb_snapshot" "old" {
  cluster_name = "old"
  name         = "old"
}

resource "aws_redshift_cluster" "new" {
  cluster_identifier  = "new"
  node_type           = "rg.xlarge"
  master_username     = "app"
  master_password     = "Invented-password1"
  skip_final_snapshot = true
}

resource "aws_redshift_cluster_snapshot" "new" {
  cluster_identifier  = aws_redshift_cluster.new.cluster_identifier
  snapshot_identifier = "new"
}

# Past 50 TB a GB costs less.
resource "aws_redshift_cluster_snapshot" "large" {
  cluster_identifier  = "large"
  snapshot_identifier = "large"
}

resource "aws_redshift_snapshot_copy" "large" {
  cluster_identifier = "large"
  destination_region = "us-east-1"
}

resource "aws_redshiftserverless_snapshot" "reports" {
  namespace_name = "reports"
  snapshot_name  = "reports"
}
