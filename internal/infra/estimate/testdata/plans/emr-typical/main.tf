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

# Three primary instances, four core ones, and the volumes the plan gives them.
resource "aws_emr_cluster" "steady" {
  name                              = "steady"
  release_label                     = "emr-7.10.0"
  service_role                      = "arn:aws:iam::123456789012:role/emr"
  keep_job_flow_alive_when_no_steps = true

  master_instance_group {
    instance_type  = "m7g.xlarge"
    instance_count = 3

    ebs_config {
      type = "gp3"
      size = 50
    }
  }

  core_instance_group {
    instance_type  = "m7i.xlarge"
    instance_count = 4

    ebs_config {
      type                 = "gp3"
      size                 = 100
      throughput           = 250
      volumes_per_instance = 2
    }
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_id        = "subnet-0123456789abcdef0"
  }
}

# It ends when its work is done, and the usage file states its hours.
resource "aws_emr_cluster" "nightly" {
  name                              = "nightly"
  release_label                     = "emr-7.10.0"
  service_role                      = "arn:aws:iam::123456789012:role/emr"
  keep_job_flow_alive_when_no_steps = false

  master_instance_group {
    instance_type = "c7i.xlarge"
    bid_price     = "0.10"
  }

  core_instance_group {
    instance_type  = "m7i.xlarge"
    instance_count = 10
    bid_price      = "0.10"
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_id        = "subnet-0123456789abcdef0"
  }
}

# It ends when it is idle, and the usage file does not say when. One instance does the work.
resource "aws_emr_cluster" "idle" {
  name                 = "idle"
  release_label        = "emr-7.10.0"
  service_role         = "arn:aws:iam::123456789012:role/emr"
  ebs_root_volume_size = 40

  auto_termination_policy {
    idle_timeout = 3600
  }

  master_instance_group {
    instance_type = "m7g.xlarge"

    ebs_config {
      type = "io1"
      size = 100
      iops = 2000
    }
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_id        = "subnet-0123456789abcdef0"
  }
}

# A core fleet in units of capacity, On-Demand and Spot.
resource "aws_emr_cluster" "fleets" {
  name          = "fleets"
  release_label = "emr-6.15.0"
  service_role  = "arn:aws:iam::123456789012:role/emr"

  master_instance_fleet {
    target_on_demand_capacity = 1

    instance_type_configs {
      instance_type = "m7g.xlarge"

      ebs_config {
        type = "gp3"
        size = 80
        iops = 4000
      }
    }
  }

  core_instance_fleet {
    target_on_demand_capacity = 9
    target_spot_capacity      = 8

    instance_type_configs {
      instance_type                              = "m7i.xlarge"
      weighted_capacity                          = 4
      bid_price_as_percentage_of_on_demand_price = 60

      ebs_config {
        type                 = "gp2"
        size                 = 120
        volumes_per_instance = 2
      }
    }
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_id        = "subnet-0123456789abcdef0"
  }
}

# A fleet of several types, and the usage file names the one it runs.
resource "aws_emr_cluster" "several" {
  name          = "several"
  release_label = "emr-6.10.0"
  service_role  = "arn:aws:iam::123456789012:role/emr"

  master_instance_fleet {
    target_on_demand_capacity = 1

    instance_type_configs {
      instance_type = "m7g.xlarge"
    }

    instance_type_configs {
      instance_type = "c7i.xlarge"
    }
  }

  core_instance_fleet {
    target_on_demand_capacity = 8

    instance_type_configs {
      instance_type     = "m7i.xlarge"
      weighted_capacity = 4

      ebs_config {
        type = "gp3"
        size = 64
      }
    }

    instance_type_configs {
      instance_type     = "c7i.xlarge"
      weighted_capacity = 2
    }
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_id        = "subnet-0123456789abcdef0"
  }
}

# An older release has a smaller root volume of another kind.
resource "aws_emr_cluster" "old" {
  name          = "old"
  release_label = "emr-6.9.1"
  service_role  = "arn:aws:iam::123456789012:role/emr"

  master_instance_group {
    instance_type = "m7i.xlarge"
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_id        = "subnet-0123456789abcdef0"
  }
}

resource "aws_emr_managed_scaling_policy" "nightly" {
  cluster_id = aws_emr_cluster.nightly.id

  compute_limits {
    unit_type                       = "Instances"
    minimum_capacity_units          = 2
    maximum_capacity_units          = 20
    maximum_ondemand_capacity_units = 2
    maximum_core_capacity_units     = 10
  }
}

resource "aws_emr_instance_group" "tasks" {
  cluster_id     = aws_emr_cluster.steady.id
  instance_type  = "c7i.xlarge"
  instance_count = 2

  ebs_config {
    size = 64
    type = "gp3"
    iops = 4000
  }
}

# The usage file says how many run, at a share of the On-Demand price.
resource "aws_emr_instance_group" "cheap" {
  cluster_id     = aws_emr_cluster.old.id
  instance_type  = "c7i.xlarge"
  instance_count = 1
  bid_price      = "0.10"
}

# No share is stated, so the Spot instance is priced at the ceiling.
resource "aws_emr_instance_group" "spot" {
  cluster_id     = aws_emr_cluster.several.id
  instance_type  = "c7i.xlarge"
  instance_count = 1
  bid_price      = "0.10"
}

resource "aws_emr_instance_fleet" "plain" {
  cluster_id                = aws_emr_cluster.old.id
  target_on_demand_capacity = 1

  instance_type_configs {
    instance_type = "c7i.xlarge"
  }
}

# The root volumes take the size the cluster states.
resource "aws_emr_instance_fleet" "extra" {
  cluster_id                = aws_emr_cluster.idle.id
  target_on_demand_capacity = 4
  target_spot_capacity      = 5

  instance_type_configs {
    instance_type     = "m7i.xlarge"
    weighted_capacity = 2
    bid_price         = "0.15"

    ebs_config {
      size = 200
      type = "st1"
    }

    ebs_config {
      size = 50
      type = "io1"
      iops = 1000
    }
  }
}
