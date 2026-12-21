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

# Provisioned IOPS on io1, which has one price for them.
resource "aws_launch_template" "io1" {
  name          = "io1"
  image_id      = "ami-00000000000000000"
  instance_type = "c7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 100
      volume_type = "io1"
      iops        = 3000
    }
  }
}

resource "aws_autoscaling_group" "io1" {
  name                = "io1"
  min_size            = 2
  max_size            = 2
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.io1.id
  }
}

# Past the last bound of io2's tiers.
resource "aws_launch_template" "tiers" {
  name          = "tiers"
  image_id      = "ami-00000000000000000"
  instance_type = "c7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 500
      volume_type = "io2"
      iops        = 100000
    }
  }
}

resource "aws_autoscaling_group" "tiers" {
  name                = "tiers"
  min_size            = 2
  max_size            = 2
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.tiers.id
  }
}

# Exactly what gp3 includes, so nothing past the storage is billed.
resource "aws_launch_template" "baseline" {
  name          = "baseline"
  image_id      = "ami-00000000000000000"
  instance_type = "c7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 40
      volume_type = "gp3"
      iops        = 3000
      throughput  = 125
    }
  }
}

resource "aws_autoscaling_group" "baseline" {
  name                = "baseline"
  min_size            = 2
  max_size            = 2
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.baseline.id
  }
}

# The magnetic type, whose usage type names no kind.
resource "aws_launch_template" "magnetic" {
  name          = "magnetic"
  image_id      = "ami-00000000000000000"
  instance_type = "c7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 30
      volume_type = "standard"
    }
  }
}

resource "aws_autoscaling_group" "magnetic" {
  name                = "magnetic"
  min_size            = 2
  max_size            = 2
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.magnetic.id
  }
}

# Its warm pool is named and not priced.
resource "aws_launch_template" "dedicated" {
  name          = "dedicated"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
      volume_type = "gp3"
    }
  }

  placement {
    tenancy = "dedicated"
  }
}

resource "aws_autoscaling_group" "dedicated" {
  name                = "dedicated"
  min_size            = 2
  max_size            = 2
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.dedicated.id
  }

  warm_pool {
    pool_state = "Stopped"
    min_size   = 1
  }
}

resource "aws_launch_template" "host" {
  name          = "host"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
      volume_type = "gp3"
    }
  }

  placement {
    tenancy = "host"
  }
}

resource "aws_autoscaling_group" "host" {
  name                = "host"
  min_size            = 1
  max_size            = 1
  desired_capacity    = 1
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id = aws_launch_template.host.id
  }
}

resource "aws_launch_configuration" "old" {
  name          = "old"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"
}

resource "aws_autoscaling_group" "old" {
  name                 = "old"
  min_size             = 1
  max_size             = 1
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = aws_launch_configuration.old.name
}

# An instance of its own with a magnetic root volume.
resource "aws_instance" "magnetic" {
  ami           = "ami-00000000000000000"
  instance_type = "c7i.large"
  subnet_id     = aws_subnet.app.id

  root_block_device {
    volume_type = "standard"
    volume_size = 30
  }
}
