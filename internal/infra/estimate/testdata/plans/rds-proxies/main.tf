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

# The proxy pays for the four vCPUs of the instance behind it.
resource "aws_db_instance" "orders" {
  engine              = "mariadb"
  engine_version      = "11.4"
  instance_class      = "db.m7g.xlarge"
  storage_type        = "gp3"
  allocated_storage   = 20
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_db_proxy_target" "orders" {
  db_proxy_name          = aws_db_proxy.mysql.name
  target_group_name      = aws_db_proxy_default_target_group.mysql.name
  db_instance_identifier = aws_db_instance.orders.identifier
}

# One vCPU, but AWS bills two at least.
resource "aws_db_instance" "tiny" {
  engine              = "mysql"
  engine_version      = "8.4"
  instance_class      = "db.t2.small"
  storage_type        = "gp2"
  allocated_storage   = 400
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
}

resource "aws_db_proxy_target" "tiny" {
  db_proxy_name          = aws_db_proxy.mysql.name
  target_group_name      = aws_db_proxy_default_target_group.mysql.name
  db_instance_identifier = aws_db_instance.tiny.identifier
}

# The standby of a Multi-AZ instance is not counted.
resource "aws_db_instance" "ha" {
  engine              = "postgres"
  engine_version      = "17.4"
  instance_class      = "db.m7g.large"
  storage_type        = "gp3"
  allocated_storage   = 20
  username            = "app"
  password            = "invented-password"
  skip_final_snapshot = true
  multi_az            = true
}

resource "aws_db_proxy_target" "ha" {
  db_proxy_name          = aws_db_proxy.postgres.name
  target_group_name      = aws_db_proxy_default_target_group.postgres.name
  db_instance_identifier = aws_db_instance.ha.identifier
}

# Every instance of a cluster counts: 16 vCPUs, and twice 4.
resource "aws_rds_cluster" "app" {
  cluster_identifier  = "app"
  engine              = "aurora-postgresql"
  engine_version      = "17.4"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster_instance" "writer" {
  cluster_identifier = aws_rds_cluster.app.id
  engine             = aws_rds_cluster.app.engine
  instance_class     = "db.r7g.4xlarge"
}

resource "aws_rds_cluster_instance" "readers" {
  count              = 2
  cluster_identifier = aws_rds_cluster.app.id
  engine             = aws_rds_cluster.app.engine
  instance_class     = "db.r7g.xlarge"
}

resource "aws_rds_cluster_instance" "elastic" {
  cluster_identifier = aws_rds_cluster.app.id
  engine             = aws_rds_cluster.app.engine
  instance_class     = "db.serverless"
}

resource "aws_db_proxy_target" "app" {
  db_proxy_name         = aws_db_proxy.postgres.name
  target_group_name     = aws_db_proxy_default_target_group.postgres.name
  db_cluster_identifier = aws_rds_cluster.app.cluster_identifier
}

# The usage file states the vCPUs of a database, whatever its instances have.
resource "aws_rds_cluster" "reports" {
  cluster_identifier  = "reports"
  engine              = "aurora-mysql"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster_instance" "reports" {
  count              = 2
  cluster_identifier = aws_rds_cluster.reports.id
  engine             = aws_rds_cluster.reports.engine
  instance_class     = "db.r7g.large"
}

resource "aws_db_proxy_target" "reports" {
  db_proxy_name         = aws_db_proxy.mysql.name
  target_group_name     = aws_db_proxy_default_target_group.mysql.name
  db_cluster_identifier = aws_rds_cluster.reports.cluster_identifier
}

resource "aws_db_proxy_target" "stated" {
  db_proxy_name         = aws_db_proxy.mysql.name
  target_group_name     = aws_db_proxy_default_target_group.mysql.name
  db_cluster_identifier = aws_rds_cluster.reports.cluster_identifier
}

# An added endpoint is billed as an interface endpoint, in two zones.
resource "aws_db_proxy_endpoint" "readers" {
  db_proxy_name          = aws_db_proxy.postgres.name
  db_proxy_endpoint_name = "readers"
  vpc_subnet_ids         = [aws_subnet.a.id, aws_subnet.b.id]
  target_role            = "READ_ONLY"
}

resource "aws_db_proxy_endpoint" "elsewhere" {
  db_proxy_name          = aws_db_proxy.postgres.name
  db_proxy_endpoint_name = "elsewhere"
  vpc_subnet_ids         = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210", "subnet-00000000000000001"]
}

resource "aws_rds_instance_state" "orders" {
  identifier = aws_db_instance.orders.identifier
  state      = "available"
}
