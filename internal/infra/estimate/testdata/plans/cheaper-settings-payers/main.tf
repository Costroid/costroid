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

# Two instances pay for the cluster's version, and one repeats it.
resource "aws_rds_cluster" "ledger" {
  engine              = "aurora-postgresql"
  engine_version      = "13.18"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster_instance" "writer" {
  cluster_identifier = aws_rds_cluster.ledger.id
  engine             = aws_rds_cluster.ledger.engine
  engine_version     = aws_rds_cluster.ledger.engine_version
  instance_class     = "db.r7g.large"
}

resource "aws_rds_cluster_instance" "reader" {
  cluster_identifier = aws_rds_cluster.ledger.id
  engine             = aws_rds_cluster.ledger.engine
  instance_class     = "db.r7g.large"
}

# A global database is made from this cluster, so it is not upgraded alone.
resource "aws_rds_cluster" "world" {
  engine              = "aurora-postgresql"
  engine_version      = "13.18"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true

  lifecycle { ignore_changes = [global_cluster_identifier] }
}

resource "aws_rds_cluster_instance" "world" {
  cluster_identifier = aws_rds_cluster.world.id
  engine             = aws_rds_cluster.world.engine
  instance_class     = "db.r7g.large"
}

resource "aws_rds_global_cluster" "world" {
  global_cluster_identifier    = "world"
  source_db_cluster_identifier = aws_rds_cluster.world.arn
  force_destroy                = true
}

# A cluster in three zones pays for its version itself.
resource "aws_rds_cluster" "shop" {
  engine                    = "mysql"
  engine_version            = "8.0.40"
  db_cluster_instance_class = "db.m6gd.large"
  storage_type              = "gp3"
  allocated_storage         = 100
  master_username           = "app"
  master_password           = "invented-password"
  skip_final_snapshot       = true
}

# The group starts two instances of the template.
resource "aws_launch_template" "web" {
  name          = "web"
  image_id      = "ami-00000000000000000"
  instance_type = "m4.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 60
      volume_type = "gp2"
    }
  }
}

resource "aws_autoscaling_group" "web" {
  availability_zones = ["eu-central-1a"]
  min_size           = 2
  max_size           = 4
  desired_capacity   = 2

  launch_template {
    id      = aws_launch_template.web.id
    version = aws_launch_template.web.latest_version
  }
}

# Part of this group runs on Spot capacity, which no list prices.
resource "aws_launch_template" "batch" {
  name          = "batch"
  image_id      = "ami-00000000000000000"
  instance_type = "m4.large"
}

resource "aws_autoscaling_group" "batch" {
  availability_zones = ["eu-central-1a"]
  min_size           = 2
  max_size           = 4
  desired_capacity   = 2

  mixed_instances_policy {
    instances_distribution {
      on_demand_base_capacity                  = 1
      on_demand_percentage_above_base_capacity = 0
    }
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.batch.id
      }
    }
  }
}

# This group names its template.
resource "aws_launch_template" "index" {
  name          = "index"
  image_id      = "ami-00000000000000000"
  instance_type = "i2.xlarge"
}

resource "aws_autoscaling_group" "index" {
  availability_zones = ["eu-central-1a"]
  min_size           = 1
  max_size           = 1

  launch_template {
    name = aws_launch_template.index.name
  }
}

# Nothing starts an instance of this one, so nothing pays for it.
resource "aws_launch_template" "spare" {
  name          = "spare"
  image_id      = "ami-00000000000000000"
  instance_type = "m4.large"
}

# One extra volume, beside a root volume the image decides.
resource "aws_instance" "files" {
  ami               = "ami-00000000000000000"
  instance_type     = "m5.large"
  availability_zone = "eu-central-1a"

  ebs_block_device {
    device_name = "/dev/sdf"
    volume_size = 1200
    volume_type = "gp2"
  }
}

# Two have no order in a plan, so an offer could not say which one it means.
resource "aws_instance" "pair" {
  ami               = "ami-00000000000000000"
  instance_type     = "m5.large"
  availability_zone = "eu-central-1a"

  ebs_block_device {
    device_name = "/dev/sdf"
    volume_size = 1200
    volume_type = "gp2"
  }
  ebs_block_device {
    device_name = "/dev/sdg"
    volume_size = 1200
    volume_type = "gp2"
  }
}
