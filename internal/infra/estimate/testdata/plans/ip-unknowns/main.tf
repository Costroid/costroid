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

# In a subnet the plan does not hold, so the plan does not say whether AWS
# gives it an address: the usage file does for the first, and not for the
# second, whose address is named with its price.
resource "aws_instance" "told" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = "subnet-00000000000000000"
}

resource "aws_instance" "untold" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"
  subnet_id     = "subnet-00000000000000000"
}

# Its interface is made elsewhere, with whatever address it has.
resource "aws_network_interface" "app" {
  subnet_id = "subnet-00000000000000000"
}

resource "aws_instance" "interface" {
  ami           = "ami-00000000000000000"
  instance_type = "m7i.large"

  primary_network_interface {
    network_interface_id = aws_network_interface.app.id
  }
}

resource "aws_eip" "interface" {
  network_interface = aws_network_interface.app.id
}

# Addresses the customer brought cost nothing.
resource "aws_eip" "brought" {
  public_ipv4_pool = "ipv4pool-ec2-00000000000000000"
}

resource "aws_eip" "outpost" {
  customer_owned_ipv4_pool = "ipv4pool-coip-00000000000000000"
}

resource "aws_eip" "amazon" {
  public_ipv4_pool = "amazon"
}

# A pool holds addresses of either kind.
resource "aws_eip" "pool" {
  ipam_pool_id = "ipam-pool-00000000000000000"
}

# The plan does not tell the subnets' zones, so the usage file counts them.
resource "aws_lb" "tcp" {
  name               = "tcp"
  load_balancer_type = "network"
  subnets            = ["subnet-00000000000000000", "subnet-11111111111111111"]
}

resource "aws_lb" "web" {
  name            = "web"
  ip_address_type = "dualstack-without-public-ipv4"
  subnets         = ["subnet-00000000000000000", "subnet-11111111111111111"]
}

# AWS allocates the addresses of a regional gateway as it expands.
resource "aws_nat_gateway" "regional" {
  vpc_id            = "vpc-00000000000000000"
  availability_mode = "regional"
}
