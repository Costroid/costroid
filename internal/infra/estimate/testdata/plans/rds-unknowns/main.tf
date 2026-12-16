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

variable "subnet_ids" {
  type    = list(string)
  default = ["subnet-00000000000000001", "subnet-00000000000000002"]
}

resource "aws_db_subnet_group" "data" {
  name       = "data"
  subnet_ids = var.subnet_ids
}

# SQL Server Enterprise with no licence model. AWS states no default, so
# licence included is assumed, and the rows say so.
resource "aws_db_instance" "erp" {
  engine               = "sqlserver-ee"
  instance_class       = "db.m6i.xlarge"
  allocated_storage    = 200
  db_subnet_group_name = aws_db_subnet_group.data.name
  username             = "app"
  password             = "invented-password"
  skip_final_snapshot  = true
}

# A version the table of support dates does not hold.
resource "aws_db_instance" "ancient" {
  engine              = "postgres"
  engine_version      = "9.6.24"
  instance_class      = "db.m7g.large"
  allocated_storage   = 20
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# A read replica of a source the plan makes: it runs the source's engine,
# version and licence, which the plan does not know for the replica itself.
resource "aws_db_instance" "primary" {
  engine              = "postgres"
  engine_version      = "13.20"
  instance_class      = "db.m7g.large"
  allocated_storage   = 100
  storage_type        = "gp3"
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_db_instance" "follower_replica" {
  replicate_source_db = aws_db_instance.primary.identifier
  instance_class      = "db.m7g.large"
  skip_final_snapshot = true
}

# A read replica of a source the plan does not make, named by its ARN: its
# engine comes from the source at apply.
resource "aws_db_instance" "replica" {
  replicate_source_db = "arn:aws:rds:eu-central-1:000000000000:db:source"
  instance_class      = "db.m7g.large"
  skip_final_snapshot = true
}

resource "aws_db_instance" "custom" {
  engine                      = "custom-oracle-ee"
  instance_class              = "db.m5.large"
  storage_type                = "gp3"
  allocated_storage           = 40
  iops                        = 15000
  username                    = "app"
  password                    = "invented-password"
  skip_final_snapshot         = true
  custom_iam_instance_profile = "AWSRDSCustomInstanceProfile"
}

resource "aws_db_instance" "watched" {
  engine                                = "postgres"
  instance_class                        = "db.m7g.large"
  allocated_storage                     = 20
  monitoring_interval                   = 60
  monitoring_role_arn                   = "arn:aws:iam::000000000000:role/monitoring"
  performance_insights_enabled          = true
  performance_insights_retention_period = 31
  username                              = "app"
  password                              = "invented-password"
  skip_final_snapshot                   = true
}

# Oracle SE2 with no licence model: AWS sells it with a licence and without,
# and states no default, so it is not priced.
resource "aws_db_instance" "oracle" {
  engine              = "oracle-se2"
  instance_class      = "db.m5.large"
  allocated_storage   = 100
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

# A version set to a value not known until apply: whether it pays for
# Extended Support is not known.
resource "aws_db_instance" "follower" {
  engine              = "mysql"
  engine_version      = aws_db_instance.ancient.engine_version_actual
  instance_class      = "db.m7g.large"
  allocated_storage   = 20
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}
