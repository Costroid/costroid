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

resource "aws_subnet" "public" {
  count                   = 2
  vpc_id                  = "vpc-00000000000000000"
  cidr_block              = "10.0.${count.index}.0/24"
  availability_zone       = ["eu-central-1a", "eu-central-1b"][count.index]
  map_public_ip_on_launch = true
}

resource "aws_subnet" "private" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.8.0/24"
  availability_zone = "eu-central-1a"
}

resource "aws_subnet" "edge" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.9.0/24"
  availability_zone = "eu-central-1-ist-1a"
}

# Asks for an address itself.
resource "aws_instance" "bastion" {
  ami                         = "ami-00000000000000000"
  instance_type               = "m7i.large"
  subnet_id                   = aws_subnet.private.id
  associate_public_ip_address = true
}

# Takes its subnet's setting, which gives it one.
resource "aws_instance" "web" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.public[0].id
}

# The Elastic IP address replaces the one its subnet would give.
resource "aws_instance" "mail" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.public[1].id
}

resource "aws_eip" "mail" {
  instance = aws_instance.mail.id
}

# Its subnet gives it none.
resource "aws_instance" "worker" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.private.id
}

resource "aws_instance" "vpn" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.public[0].id
}

resource "aws_eip" "vpn" {
}

resource "aws_eip_association" "vpn" {
  allocation_id = aws_eip.vpn.id
  instance_id   = aws_instance.vpn.id
}

resource "aws_eip" "nat" {
}

resource "aws_nat_gateway" "egress" {
  allocation_id = aws_eip.nat.id
  subnet_id     = aws_subnet.public[0].id
}

# In Istanbul's own border group, at Istanbul's price.
resource "aws_eip" "edge" {
  network_border_group = "eu-central-1-ist-1"
}

# AWS gives a network load balancer one address in each of its two zones.
resource "aws_lb" "tcp" {
  name               = "tcp"
  load_balancer_type = "network"
  subnets            = aws_subnet.public[*].id
}

# This one brings an Elastic IP address of its own.
resource "aws_eip" "fixed" {
}

resource "aws_lb" "fixed" {
  name               = "fixed"
  load_balancer_type = "network"

  subnet_mapping {
    subnet_id     = aws_subnet.public[0].id
    allocation_id = aws_eip.fixed.id
  }
}

resource "aws_lb" "web" {
  name    = "web"
  subnets = aws_subnet.public[*].id
}

resource "aws_lb" "internal" {
  name     = "internal"
  internal = true
  subnets  = aws_subnet.public[*].id
}

resource "aws_elb" "legacy" {
  subnets = aws_subnet.public[*].id

  listener {
    instance_port     = 80
    instance_protocol = "http"
    lb_port           = 80
    lb_protocol       = "http"
  }
}

# A regional gateway that lists its zones, each with an address.
resource "aws_eip" "regional" {
  count = 2
}

resource "aws_nat_gateway" "regional" {
  vpc_id            = "vpc-00000000000000000"
  availability_mode = "regional"

  availability_zone_address {
    availability_zone = "eu-central-1a"
    allocation_ids    = [aws_eip.regional[0].id]
  }

  availability_zone_address {
    availability_zone = "eu-central-1b"
    allocation_ids    = [aws_eip.regional[1].id]
  }
}

# A gateway with a second address, a balancer named by its older type, and
# an address asked of Amazon's own pool.
resource "aws_eip" "second" {
  public_ipv4_pool = "amazon"
}

resource "aws_nat_gateway" "wide" {
  allocation_id            = "eipalloc-00000000000000000"
  secondary_allocation_ids = [aws_eip.second.id]
  subnet_id                = aws_subnet.public[0].id
}

resource "aws_eip" "older" {
}

resource "aws_alb" "older" {
  name               = "older"
  load_balancer_type = "network"

  subnet_mapping {
    subnet_id     = aws_subnet.public[0].id
    allocation_id = aws_eip.older.id
  }
}
