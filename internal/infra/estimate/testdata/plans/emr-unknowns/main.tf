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

resource "terraform_data" "word" {}

# A type known at apply.
resource "aws_emr_cluster" "type" {
  name          = "type"
  release_label = "emr-7.10.0"
  service_role  = "arn:aws:iam::123456789012:role/emr"

  master_instance_group {
    instance_type = terraform_data.word.id
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_id        = "subnet-0123456789abcdef0"
  }
}

# A release known at apply.
resource "aws_emr_cluster" "release" {
  name          = "release"
  release_label = terraform_data.word.id
  service_role  = "arn:aws:iam::123456789012:role/emr"

  master_instance_group {
    instance_type = "m7i.xlarge"
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_id        = "subnet-0123456789abcdef0"
  }
}

# A fleet of several types, and no word on which it runs.
resource "aws_emr_cluster" "unnamed" {
  name          = "unnamed"
  release_label = "emr-7.10.0"
  service_role  = "arn:aws:iam::123456789012:role/emr"

  master_instance_fleet {
    target_on_demand_capacity = 1

    instance_type_configs {
      instance_type = "m7g.xlarge"

      ebs_config {
        type = "gp3"
        size = 64
      }
    }

    instance_type_configs {
      instance_type = "c7i.xlarge"
    }
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_id        = "subnet-0123456789abcdef0"
  }
}

# Its cluster is not in the plan.
resource "aws_emr_instance_group" "elsewhere" {
  cluster_id     = "j-0123456789ABC"
  instance_type  = "c7i.xlarge"
  instance_count = 1
}

resource "aws_emr_instance_fleet" "elsewhere" {
  cluster_id                = "j-0123456789ABC"
  target_on_demand_capacity = 1

  instance_type_configs {
    instance_type = "m7i.xlarge"
  }

  instance_type_configs {
    instance_type = "c7i.xlarge"

    ebs_config {
      size = 64
      type = "gp3"
    }
  }
}

# A plan that does not say how many instances it has.
resource "aws_emr_instance_group" "uncounted" {
  cluster_id    = "j-0123456789ABC"
  instance_type = "c7i.xlarge"
}
