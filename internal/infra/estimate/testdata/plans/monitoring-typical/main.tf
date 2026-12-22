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

resource "aws_subnet" "app" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.0.0/24"
  availability_zone = "eu-central-1a"
}

# Detailed monitoring with the number of metrics AWS's example gives, and with
# the number the usage file gives.
resource "aws_instance" "watched" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.app.id
  monitoring    = true

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

resource "aws_instance" "counted" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.app.id
  monitoring    = true

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

# Unlimited mode: T3 unless it is told otherwise, T2 only when it is told.
resource "aws_instance" "t3" {
  ami           = "ami-00000000000000000"
  instance_type = "t3.medium"
  subnet_id     = aws_subnet.app.id

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

resource "aws_instance" "t3_windows" {
  ami           = "ami-00000000000000000"
  instance_type = "t3.medium"
  subnet_id     = aws_subnet.app.id

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

resource "aws_instance" "t3_standard" {
  ami           = "ami-00000000000000000"
  instance_type = "t3.medium"
  subnet_id     = aws_subnet.app.id

  credit_specification {
    cpu_credits = "standard"
  }

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

resource "aws_instance" "t2" {
  ami           = "ami-00000000000000000"
  instance_type = "t2.medium"
  subnet_id     = aws_subnet.app.id

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

resource "aws_instance" "t2_unlimited" {
  ami           = "ami-00000000000000000"
  instance_type = "t2.medium"
  subnet_id     = aws_subnet.app.id

  credit_specification {
    cpu_credits = "unlimited"
  }

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

resource "aws_launch_template" "burst" {
  name          = "burst"
  image_id      = "ami-00000000000000000"
  instance_type = "t3.medium"

  monitoring {
    enabled = true
  }
}

# Enough metrics to reach every price of one.
resource "aws_autoscaling_group" "burst" {
  name                = "burst"
  min_size            = 2000
  max_size            = 2000
  desired_capacity    = 2000
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.burst.id
  }
}

resource "aws_eks_node_group" "burst" {
  cluster_name    = "main"
  node_group_name = "burst"
  node_role_arn   = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids      = [aws_subnet.app.id]

  scaling_config {
    desired_size = 2
    max_size     = 2
    min_size     = 2
  }

  launch_template {
    id      = aws_launch_template.burst.id
    version = "1"
  }
}

resource "aws_db_instance" "orders" {
  identifier          = "orders"
  engine              = "postgres"
  engine_version      = "17.4"
  instance_class      = "db.m7g.large"
  allocated_storage   = 50
  storage_type        = "gp3"
  availability_zone   = "eu-central-1a"
  username            = "invented"
  password            = "invented"
  monitoring_interval = 1
  monitoring_role_arn = "arn:aws:iam::000000000000:role/monitoring"
}

resource "aws_rds_cluster" "app" {
  cluster_identifier = "app"
  engine             = "aurora-postgresql"
  engine_version     = "17.4"
  master_username    = "invented"
  master_password    = "invented"
}

resource "aws_rds_cluster_instance" "app" {
  identifier          = "app"
  cluster_identifier  = aws_rds_cluster.app.id
  engine              = aws_rds_cluster.app.engine
  instance_class      = "db.r7g.large"
  availability_zone   = "eu-central-1a"
  monitoring_interval = 60
  monitoring_role_arn = "arn:aws:iam::000000000000:role/monitoring"
}

# Windows has a price of its own for CPU credits.
resource "aws_autoscaling_group" "windows" {
  name                = "windows"
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.burst.id
  }
}

resource "aws_eks_node_group" "windows" {
  cluster_name    = "main"
  node_group_name = "windows"
  node_role_arn   = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids      = [aws_subnet.app.id]
  ami_type        = "WINDOWS_CORE_2022_x86_64"

  scaling_config {
    desired_size = 1
    max_size     = 1
    min_size     = 1
  }

  launch_template {
    id      = aws_launch_template.burst.id
    version = "1"
  }
}

# An Aurora instance of a burstable class, whose credits the usage file gives.
resource "aws_rds_cluster" "small" {
  cluster_identifier = "small"
  engine             = "aurora-mysql"
  engine_version     = "8.0.mysql_aurora.3.10.0"
  master_username    = "invented"
  master_password    = "invented"
}

resource "aws_rds_cluster_instance" "small" {
  identifier         = "small"
  cluster_identifier = aws_rds_cluster.small.id
  engine             = aws_rds_cluster.small.engine
  instance_class     = "db.t4g.medium"
  availability_zone  = "eu-central-1a"
}
