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

resource "aws_launch_template" "web" {
  name          = "web"
  image_id      = "ami-00000000000000000"
  instance_type = "m7g.large"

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

# One On-Demand instance, half of the other three rounded up, and one of Spot.
resource "aws_autoscaling_group" "split" {
  name                = "split"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 4
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = "m7i.large"
      }
      override {
        instance_type = "c7i.large"
      }
    }
    instances_distribution {
      on_demand_base_capacity                  = 1
      on_demand_percentage_above_base_capacity = 50
      spot_max_price                           = "0.05"
    }
  }
}

# Ten units, 25% of them On-Demand: three units are two instances of weight 2, and seven are four.
resource "aws_autoscaling_group" "weighted" {
  name                = "weighted"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 10
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_name = aws_launch_template.web.name
      }
      override {
        instance_type     = "m7i.large"
        weighted_capacity = "2"
      }
      override {
        instance_type     = "c7i.large"
        weighted_capacity = "1"
      }
    }
    instances_distribution {
      on_demand_percentage_above_base_capacity = 25
    }
  }
}

# The usage file names the second type, whose weight is 1.
resource "aws_autoscaling_group" "chosen" {
  name                = "chosen"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 10
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type     = "m7i.large"
        weighted_capacity = "2"
      }
      override {
        instance_type     = "c7i.large"
        weighted_capacity = "1"
      }
    }
    instances_distribution {
      on_demand_percentage_above_base_capacity = 25
    }
  }
}

# Two of three are 2.01 at 67%, and AWS rounds up.
resource "aws_autoscaling_group" "third" {
  name                = "third"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 3
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = "m7i.large"
      }
      override {
        instance_type = "c7i.large"
      }
    }
    instances_distribution {
      on_demand_percentage_above_base_capacity = 67
    }
  }
}

# No distribution: every instance is On-Demand.
resource "aws_autoscaling_group" "steady" {
  name                = "steady"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 4
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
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

# The base is larger than the group.
resource "aws_autoscaling_group" "small" {
  name                = "small"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = "m7i.large"
      }
      override {
        instance_type = "c7i.large"
      }
    }
    instances_distribution {
      on_demand_base_capacity                  = 6
      on_demand_percentage_above_base_capacity = 0
    }
  }
}

# Spot instances alone, whose volumes are priced.
resource "aws_autoscaling_group" "spot" {
  name                = "spot"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 4
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = "m7i.large"
      }
      override {
        instance_type = "c7i.large"
      }
    }
    instances_distribution {
      on_demand_percentage_above_base_capacity = 0
    }
  }
}

# The provider reads a share the block leaves out as 0, so this group is Spot alone.
resource "aws_autoscaling_group" "unstated" {
  name                = "unstated"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 4
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = "m7i.large"
      }
      override {
        instance_type = "c7i.large"
      }
    }
    instances_distribution {
      spot_allocation_strategy = "price-capacity-optimized"
    }
  }
}

# No list of types: the one of the template.
resource "aws_autoscaling_group" "template" {
  name                = "template"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }

    }

  }
}

# AWS runs the cheapest type, and the estimate the first.
resource "aws_autoscaling_group" "cheapest" {
  name                = "cheapest"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = "m7i.large"
      }
      override {
        instance_type = "c7i.large"
      }
    }
    instances_distribution {
      on_demand_allocation_strategy            = "lowest-price"
      on_demand_percentage_above_base_capacity = 100
    }
  }
}

# The usage file states which type is the cheapest.
resource "aws_autoscaling_group" "cheapest_stated" {
  name                = "cheapest_stated"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = "m7i.large"
      }
      override {
        instance_type = "c7i.large"
      }
    }
    instances_distribution {
      on_demand_allocation_strategy            = "lowest-price"
      on_demand_percentage_above_base_capacity = 100
    }
  }
}

# A policy that picks types by their attributes needs the type.
resource "aws_autoscaling_group" "attributes" {
  name                = "attributes"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 2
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
      on_demand_allocation_strategy            = "lowest-price"
      on_demand_percentage_above_base_capacity = 100
    }
  }
}

# It is priced with the type, and a size in vCPUs with the instances.
resource "aws_autoscaling_group" "attributes_stated" {
  name                  = "attributes_stated"
  min_size              = 1
  max_size              = 20
  desired_capacity      = 24
  desired_capacity_type = "vcpu"
  vpc_zone_identifier   = [aws_subnet.a.id]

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
      on_demand_allocation_strategy            = "lowest-price"
      on_demand_percentage_above_base_capacity = 100
    }
  }
}

# One type has a template of its own.
resource "aws_autoscaling_group" "own_template" {
  name                = "own_template"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 1
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.web.id
      }
      override {
        instance_type = "m7i.large"
      }
      override {
        instance_type = "m7g.large"
        launch_template_specification {
          launch_template_name = "arm"
        }
      }
    }

  }
}

resource "aws_launch_template" "burst" {
  name     = "burst"
  image_id = "ami-00000000000000000"
}

# A burstable type of the policy runs in unlimited mode, as AWS starts it.
resource "aws_autoscaling_group" "burst" {
  name                = "burst"
  min_size            = 1
  max_size            = 20
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.a.id]

  mixed_instances_policy {
    launch_template {
      launch_template_specification {
        launch_template_id = aws_launch_template.burst.id
      }
      override {
        instance_type = "t3.medium"
      }
    }

  }
}
