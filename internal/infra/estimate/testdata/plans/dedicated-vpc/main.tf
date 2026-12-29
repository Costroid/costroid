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

# Every instance in this VPC is a Dedicated Instance, whatever starts it. A list
# of subnets names it once for each.
resource "aws_vpc" "alone" {
  cidr_block       = "10.0.0.0/16"
  instance_tenancy = "dedicated"
}

resource "aws_subnet" "alone" {
  count = 2

  vpc_id            = aws_vpc.alone.id
  cidr_block        = "10.0.${count.index}.0/24"
  availability_zone = ["eu-central-1a", "eu-central-1b"][count.index]
}

resource "aws_subnet" "third" {
  vpc_id            = aws_vpc.alone.id
  cidr_block        = "10.0.2.0/24"
  availability_zone = "eu-central-1c"
}

resource "aws_launch_template" "plain" {
  image_id      = "ami-0123456789abcdef0"
  instance_type = "m7i.large"
}

resource "aws_autoscaling_group" "alone" {
  name                = "alone"
  min_size            = 2
  max_size            = 4
  vpc_zone_identifier = concat(aws_subnet.alone[*].id, [aws_subnet.third.id])

  launch_template {
    id      = aws_launch_template.plain.id
    version = "$Latest"
  }
}

# A launch configuration that asks for shared hardware gets none here.
resource "aws_launch_configuration" "shared" {
  image_id          = "ami-0123456789abcdef0"
  instance_type     = "m7i.large"
  placement_tenancy = "default"
  enable_monitoring = false
}

resource "aws_autoscaling_group" "configured" {
  name                 = "configured"
  min_size             = 1
  max_size             = 1
  launch_configuration = aws_launch_configuration.shared.name
  vpc_zone_identifier  = [aws_subnet.third.id]
}

resource "aws_ec2_fleet" "alone" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.plain.id
      version            = "1"
    }

    override {
      subnet_id = aws_subnet.alone[0].id
    }

    override {
      subnet_id = aws_subnet.alone[1].id
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 2
  }
}

resource "aws_spot_fleet_request" "alone" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 3

  launch_template_config {
    launch_template_specification {
      id      = aws_launch_template.plain.id
      version = "1"
    }

    overrides {
      subnet_id = aws_subnet.alone[0].id
    }

    overrides {
      subnet_id = aws_subnet.third.id
    }
  }
}

# These ask for shared hardware too, and get none.
resource "aws_instance" "shared" {
  ami           = "ami-0123456789abcdef0"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.third.id
  tenancy       = "default"
}

resource "aws_spot_instance_request" "shared" {
  ami           = "ami-0123456789abcdef0"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.third.id
  tenancy       = "default"
}

resource "aws_spot_fleet_request" "shared" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 2

  launch_specification {
    ami               = "ami-0123456789abcdef0"
    instance_type     = "m7i.large"
    placement_tenancy = "default"
    subnet_id         = aws_subnet.third.id
  }
}

resource "aws_launch_template" "shared" {
  image_id      = "ami-0123456789abcdef0"
  instance_type = "m7i.large"

  placement {
    tenancy = "default"
  }
}

resource "aws_ec2_fleet" "shared" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.shared.id
      version            = "1"
    }

    override {
      subnet_id = aws_subnet.third.id
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 2
  }
}

# The rest are priced as on shared hardware, and say so.
resource "aws_batch_compute_environment" "alone" {
  name = "alone"
  type = "MANAGED"

  compute_resources {
    type               = "EC2"
    max_vcpus          = 64
    min_vcpus          = 0
    instance_type      = ["m7i.large"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = aws_subnet.alone[*].id
  }
}

resource "aws_eks_cluster" "alone" {
  name                          = "alone"
  role_arn                      = "arn:aws:iam::123456789012:role/cluster"
  version                       = "1.36"
  bootstrap_self_managed_addons = false

  access_config {
    authentication_mode = "API"
  }

  compute_config {
    enabled       = true
    node_pools    = ["general-purpose"]
    node_role_arn = "arn:aws:iam::123456789012:role/nodes"
  }

  kubernetes_network_config {
    elastic_load_balancing {
      enabled = true
    }
  }

  storage_config {
    block_storage {
      enabled = true
    }
  }

  vpc_config {
    subnet_ids = aws_subnet.alone[*].id
  }
}

resource "aws_eks_node_group" "alone" {
  cluster_name   = aws_eks_cluster.alone.name
  node_role_arn  = "arn:aws:iam::123456789012:role/nodes"
  subnet_ids     = aws_subnet.alone[*].id
  instance_types = ["m7i.large"]

  scaling_config {
    desired_size = 2
    max_size     = 4
    min_size     = 2
  }
}

resource "aws_elastic_beanstalk_environment" "alone" {
  name                = "alone"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "InstanceType"
    value     = "m7i.large"
  }

  setting {
    namespace = "aws:ec2:vpc"
    name      = "VPCId"
    value     = aws_vpc.alone.id
  }

  setting {
    namespace = "aws:ec2:vpc"
    name      = "Subnets"
    value     = join(",", aws_subnet.alone[*].id)
  }
}

resource "aws_emr_cluster" "alone" {
  name                              = "alone"
  release_label                     = "emr-7.10.0"
  service_role                      = "arn:aws:iam::123456789012:role/emr"
  keep_job_flow_alive_when_no_steps = true

  master_instance_group {
    instance_type = "m7i.xlarge"
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_id        = aws_subnet.third.id
  }
}

resource "aws_emr_instance_group" "alone" {
  cluster_id     = aws_emr_cluster.alone.id
  instance_type  = "m7i.xlarge"
  instance_count = 2
}

resource "aws_emr_cluster" "fleets" {
  name                              = "fleets"
  release_label                     = "emr-7.10.0"
  service_role                      = "arn:aws:iam::123456789012:role/emr"
  keep_job_flow_alive_when_no_steps = true

  master_instance_fleet {
    target_on_demand_capacity = 1

    instance_type_configs {
      instance_type = "m7i.xlarge"
    }
  }

  ec2_attributes {
    instance_profile = "arn:aws:iam::123456789012:instance-profile/emr"
    subnet_ids       = aws_subnet.alone[*].id
  }
}

resource "aws_emr_instance_fleet" "alone" {
  cluster_id                = aws_emr_cluster.fleets.id
  target_on_demand_capacity = 1

  instance_type_configs {
    instance_type = "m7i.xlarge"
  }
}

resource "aws_lambda_capacity_provider" "alone" {
  name = "alone"

  instance_requirements = [{
    allowed_instance_types  = ["m7i.large"]
    architectures           = ["x86_64"]
    excluded_instance_types = null
  }]

  permissions_config {
    capacity_provider_operator_role_arn = "arn:aws:iam::123456789012:role/lambda"
  }

  vpc_config {
    security_group_ids = ["sg-0123456789abcdef0"]
    subnet_ids         = aws_subnet.alone[*].id
  }
}

# These run on shared hardware, in a VPC of the usual kind.
resource "aws_vpc" "main" {
  cidr_block = "10.1.0.0/16"
}

resource "aws_subnet" "main" {
  count = 2

  vpc_id            = aws_vpc.main.id
  cidr_block        = "10.1.${count.index}.0/24"
  availability_zone = ["eu-central-1a", "eu-central-1b"][count.index]
}

resource "aws_autoscaling_group" "main" {
  name                = "main"
  min_size            = 2
  max_size            = 4
  vpc_zone_identifier = aws_subnet.main[*].id

  launch_template {
    id      = aws_launch_template.plain.id
    version = "$Latest"
  }
}

resource "aws_eks_node_group" "main" {
  cluster_name   = aws_eks_cluster.alone.name
  node_role_arn  = "arn:aws:iam::123456789012:role/nodes"
  subnet_ids     = aws_subnet.main[*].id
  instance_types = ["m7i.large"]

  scaling_config {
    desired_size = 2
    max_size     = 4
    min_size     = 2
  }
}
