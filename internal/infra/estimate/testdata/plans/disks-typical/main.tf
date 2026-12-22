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

resource "aws_instance" "db" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.app.id

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  ebs_block_device {
    device_name = "/dev/sdf"
    volume_type = "gp3"
    volume_size = 300
    iops        = 8000
    throughput  = 500
  }

  ebs_block_device {
    device_name = "/dev/sdg"
    volume_type = "io2"
    volume_size = 400
    iops        = 90000
  }

  ebs_block_device {
    device_name = "/dev/sdh"
    volume_type = "io1"
    volume_size = 50
    iops        = 1500
  }

  ebs_block_device {
    device_name = "/dev/sdi"
    volume_type = "standard"
    volume_size = 70
  }
}

# The type is left to AWS, so the volume is named and not priced.
resource "aws_instance" "untyped" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.app.id

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  ebs_block_device {
    device_name = "/dev/sdf"
    volume_size = 300
  }
}

# Three volumes on each instance, and an instance store device, which costs
# nothing.
resource "aws_launch_template" "data" {
  name          = "data"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 30
      volume_type = "gp3"
    }
  }

  block_device_mappings {
    device_name  = "/dev/xvdb"
    virtual_name = "ephemeral0"
  }

  block_device_mappings {
    device_name = "/dev/xvdc"
    ebs {
      volume_size = 200
      volume_type = "gp3"
      iops        = 4000
      throughput  = 250
    }
  }

  block_device_mappings {
    device_name = "/dev/xvdd"
    ebs {
      volume_size = 80
      volume_type = "io2"
      iops        = 40000
    }
  }
}

resource "aws_autoscaling_group" "data" {
  name                = "data"
  min_size            = 2
  max_size            = 2
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.data.id
  }
}

resource "aws_eks_node_group" "data" {
  cluster_name    = "main"
  node_group_name = "data"
  node_role_arn   = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids      = [aws_subnet.app.id]

  scaling_config {
    desired_size = 3
    max_size     = 3
    min_size     = 3
  }

  launch_template {
    id      = aws_launch_template.data.id
    version = "1"
  }
}

# A gp3 volume with what the storage includes, and io2 in its second tier.
resource "aws_instance" "cache" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.app.id

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  ebs_block_device {
    device_name = "/dev/sdf"
    volume_type = "gp3"
    volume_size = 60
  }

  ebs_block_device {
    device_name = "/dev/sdg"
    volume_type = "io2"
    volume_size = 90
    iops        = 40000
  }
}
