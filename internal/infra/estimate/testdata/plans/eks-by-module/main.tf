terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "5.100.0" }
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

# A module that takes its node groups as a map hands on null for a setting that
# neither a group nor its defaults state. The plan shows it as known after apply.
module "cluster" {
  source = "./cluster"
  name   = "web"

  groups = {
    web = {
      instance_types = ["m7i.large"]
    }
    batch = {
      instance_types = ["m7i.large"]
      capacity_type  = "SPOT"
    }
    windows = {
      instance_types = ["m7i.large"]
      ami_type       = "WINDOWS_CORE_2022_x86_64"
    }
  }
}

# The same holds for a service that names capacity providers, whose launch type
# is null, and for a VPN connection.
module "others" {
  source  = "./others"
  service = { providers = { FARGATE = 1 } }
  vpn     = {}
}
