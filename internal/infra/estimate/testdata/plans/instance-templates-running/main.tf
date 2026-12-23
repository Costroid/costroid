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

# The plan holds the newest version of the template, 3. The default is 1.
resource "aws_launch_template" "web" {
  name          = "web"
  image_id      = "ami-00000000000000000"
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
      volume_type = "gp3"
    }
  }

  network_interfaces {
    associate_public_ip_address = false
  }
}

# These run a version the plan does not hold. The second states its own type.
resource "aws_instance" "default" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = aws_launch_template.web.id
  }
}

resource "aws_instance" "typed" {
  availability_zone = "eu-central-1a"
  instance_type     = "c7i.large"

  launch_template {
    id = aws_launch_template.web.id
  }
}

resource "aws_instance" "second" {
  availability_zone = "eu-central-1a"

  launch_template {
    id      = aws_launch_template.web.id
    version = "2"
  }
}

# These run the newest.
resource "aws_instance" "latest" {
  availability_zone = "eu-central-1a"

  launch_template {
    id      = aws_launch_template.web.id
    version = "$Latest"
  }
}

resource "aws_instance" "third" {
  availability_zone = "eu-central-1a"

  launch_template {
    id      = aws_launch_template.web.id
    version = "3"
  }
}

# The newest version of this one is made by the change, and is not the default.
resource "aws_launch_template" "batch" {
  name          = "batch"
  image_id      = "ami-00000000000000000"
  instance_type = "c7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
      volume_type = "gp3"
    }
  }

  network_interfaces {
    associate_public_ip_address = false
  }
}

resource "aws_instance" "batch_default" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = aws_launch_template.batch.id
  }
}

resource "aws_instance" "batch_newest" {
  availability_zone = "eu-central-1a"

  launch_template {
    id      = aws_launch_template.batch.id
    version = aws_launch_template.batch.latest_version
  }
}

# This one runs, and keeps the type and the volumes it was made with, which the
# plan holds. The template has another type since.
resource "aws_instance" "running" {
  availability_zone = "eu-central-1a"

  launch_template {
    id = aws_launch_template.batch.id
  }
}
