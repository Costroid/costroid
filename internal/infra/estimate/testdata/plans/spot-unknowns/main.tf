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

resource "terraform_data" "word" {}

# Whether it is of Spot is known at apply.
resource "aws_instance" "market" {
  ami                         = "ami-00000000000000000"
  instance_type               = "m7i.large"
  subnet_id                   = aws_subnet.a.id
  associate_public_ip_address = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  instance_market_options {
    market_type = terraform_data.word.id
  }
}

resource "aws_launch_template" "market" {
  name          = "market"
  image_id      = "ami-00000000000000000"
  instance_type = "c7i.large"

  instance_market_options {
    market_type = terraform_data.word.id
  }
}

resource "aws_instance" "template" {
  instance_type               = "c7i.large"
  subnet_id                   = aws_subnet.a.id
  associate_public_ip_address = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  launch_template {
    id = aws_launch_template.market.id
  }
}

# The options alone, with no market named.
resource "aws_instance" "unnamed" {
  ami                         = "ami-00000000000000000"
  instance_type               = "m7i.large"
  subnet_id                   = aws_subnet.a.id
  associate_public_ip_address = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }

  instance_market_options {
    spot_options {
      instance_interruption_behavior = "terminate"
    }
  }
}

resource "aws_spot_instance_request" "type" {
  ami                         = "ami-00000000000000000"
  instance_type               = terraform_data.word.id
  subnet_id                   = aws_subnet.a.id
  associate_public_ip_address = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

# Whether the configuration states a Spot price is known at apply.
resource "aws_launch_configuration" "later" {
  name                        = "later"
  image_id                    = "ami-00000000000000000"
  instance_type               = "c7i.large"
  spot_price                  = terraform_data.word.id
  associate_public_ip_address = false

  root_block_device {
    volume_type = "gp3"
    volume_size = 20
  }
}

resource "aws_autoscaling_group" "later" {
  name                 = "later"
  min_size             = 1
  max_size             = 4
  desired_capacity     = 2
  launch_configuration = aws_launch_configuration.later.name
  vpc_zone_identifier  = [aws_subnet.a.id]
}
