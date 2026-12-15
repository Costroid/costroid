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


resource "aws_instance" "io2_root" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  subnet_id         = "subnet-00000000000000000"
  availability_zone = "eu-central-1a"
  root_block_device {
    volume_size = 50
    volume_type = "io2"
    iops        = 50000
  }
}

resource "aws_instance" "io2_root_tiers" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  subnet_id         = "subnet-00000000000000000"
  availability_zone = "eu-central-1a"
  root_block_device {
    volume_size = 50
    volume_type = "io2"
    iops        = 70000
  }
}

resource "aws_instance" "io1_root" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  subnet_id         = "subnet-00000000000000000"
  availability_zone = "eu-central-1a"
  root_block_device {
    volume_size = 40
    volume_type = "io1"
    iops        = 2000
  }
}

resource "aws_instance" "gp3_root" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  subnet_id         = "subnet-00000000000000000"
  availability_zone = "eu-central-1a"
  root_block_device {
    volume_size = 40
    volume_type = "gp3"
    iops        = 4000
    throughput  = 200
  }
}

resource "aws_instance" "dedicated" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  subnet_id         = "subnet-00000000000000000"
  availability_zone = "eu-central-1a"
  tenancy           = "dedicated"
  root_block_device {
    volume_size = 20
    volume_type = "gp3"
  }
}

resource "aws_instance" "host" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  subnet_id         = "subnet-00000000000000000"
  availability_zone = "eu-central-1a"
  tenancy           = "host"
  host_id           = "h-00000000000000000"
  root_block_device {
    volume_size = 20
    volume_type = "gp3"
  }
}

resource "aws_instance" "windows" {
  ami               = "ami-00000000000000000"
  instance_type     = "m7i.large"
  subnet_id         = "subnet-00000000000000000"
  availability_zone = "eu-central-1a"
  root_block_device {
    volume_size = 30
    volume_type = "gp3"
  }
}

resource "aws_nat_gateway" "regional" {
  availability_mode = "regional"
  vpc_id            = "vpc-00000000000000000"
  availability_zone_address {
    availability_zone = "eu-central-1a"
    allocation_ids    = ["eipalloc-00000000000000001"]
  }
  availability_zone_address {
    availability_zone = "eu-central-1b"
    allocation_ids    = ["eipalloc-00000000000000002"]
  }
  availability_zone_address {
    availability_zone = "eu-central-1c"
    allocation_ids    = ["eipalloc-00000000000000003"]
  }
}
