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

resource "terraform_data" "type" {}

resource "aws_launch_template" "web" {
  name          = "web"
  image_id      = "ami-00000000000000000"
  instance_type = "m7g.large"
}

# The type is not known until apply.
resource "aws_autoscaling_group" "type" {
  name                = "type"
  min_size            = 1
  max_size            = 20
  desired_capacity = 4
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = terraform_data.type.id
      }
    }

  }
}

# The weight is not known until apply.
resource "aws_autoscaling_group" "weight" {
  name                = "weight"
  min_size            = 1
  max_size            = 20
  desired_capacity = 4
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = "m7i.large"
        weighted_capacity = terraform_data.type.id
      }
    }

  }
}

# A template the plan does not hold.
resource "aws_autoscaling_group" "template" {
  name                = "template"
  min_size            = 1
  max_size            = 20
  desired_capacity = 4
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = "lt-00000000000000000"
      }
      override {
        instance_type = "m7i.large"
      }
      override {
        instance_type = "c7i.large"
      }
    }

  }
}

# A size in memory, and no number of instances.
resource "aws_autoscaling_group" "size" {
  name                = "size"
  min_size            = 1
  max_size            = 20
  desired_capacity = 4096
  desired_capacity_type = "memory-mib"
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_requirements {
          vcpu_count {
            min = 2
            max = 4
          }
          memory_mib {
            min = 4096
          }
        }
      }
    }
    instances_distribution {
      on_demand_allocation_strategy = "lowest-price"
      on_demand_percentage_above_base_capacity = 100
    }
  }
}
