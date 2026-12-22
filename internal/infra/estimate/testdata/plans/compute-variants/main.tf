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

resource "aws_launch_template" "app" {
  name          = "app"
  image_id      = "ami-0123456789abcdef0"
  instance_type = "m7g.xlarge"
}

resource "aws_spot_fleet_request" "on_demand_only" {
  iam_fleet_role            = "arn:aws:iam::123456789012:role/fleet"
  target_capacity           = 3
  on_demand_target_capacity = 3

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = "c7i.large"
  }
}

resource "aws_spot_fleet_request" "several" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 4

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = "m7i.large"
  }

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = "m7i.xlarge"
  }
}

resource "aws_spot_fleet_request" "some_weights" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 6

  launch_specification {
    ami               = "ami-0123456789abcdef0"
    instance_type     = "m7i.large"
    weighted_capacity = "2"
  }

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = "m7i.xlarge"
  }
}

resource "aws_ec2_fleet" "same_weights" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }

    override {
      instance_type     = "m7i.large"
      weighted_capacity = 2
    }

    override {
      instance_type     = "m7i.xlarge"
      weighted_capacity = 2
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "spot"
    total_target_capacity        = 10
  }
}

resource "aws_ec2_fleet" "some_weights" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }

    override {
      instance_type     = "m7i.large"
      weighted_capacity = 2
    }

    override {
      instance_type = "m7i.xlarge"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "spot"
    total_target_capacity        = 6
  }
}

# The usage file states fewer instances than the target.
resource "aws_ec2_fleet" "stated" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }

    override {
      instance_type = "m7i.large"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 4
  }
}

resource "aws_batch_compute_environment" "spot" {
  name = "spot"
  type = "MANAGED"

  compute_resources {
    type               = "SPOT"
    max_vcpus          = 64
    min_vcpus          = 0
    instance_type      = ["m7g.large"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]
  }
}

resource "aws_batch_compute_environment" "fargate_spot" {
  name = "fargate_spot"
  type = "MANAGED"

  compute_resources {
    type               = "FARGATE_SPOT"
    max_vcpus          = 64
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]
  }
}

# It keeps 16 vCPUs, and the usage file states nothing.
resource "aws_batch_compute_environment" "least" {
  name = "least"
  type = "MANAGED"

  compute_resources {
    type               = "EC2"
    max_vcpus          = 64
    min_vcpus          = 16
    instance_type      = ["c7i.large"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]
  }
}

resource "aws_batch_compute_environment" "idle" {
  name = "idle"
  type = "MANAGED"

  compute_resources {
    type               = "EC2"
    max_vcpus          = 64
    min_vcpus          = 0
    instance_type      = ["c7i.large"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]
  }
}

resource "aws_batch_compute_environment" "family" {
  name = "family"
  type = "MANAGED"

  compute_resources {
    type               = "EC2"
    max_vcpus          = 64
    min_vcpus          = 0
    instance_type      = ["c7g"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]
  }
}

resource "aws_ebs_volume" "included" {
  availability_zone = "eu-central-1a"
  size              = 60
  type              = "gp3"
}

resource "aws_ebs_volume" "fast" {
  availability_zone = "eu-central-1a"
  size              = 500
  type              = "io2"
  iops              = 32000
}

resource "aws_ebs_volume_copy" "included" {
  source_volume_id = aws_ebs_volume.included.id
}

resource "aws_ebs_volume_copy" "same" {
  source_volume_id = aws_ebs_volume.fast.id
}

resource "aws_ebs_volume_copy" "faster" {
  source_volume_id = aws_ebs_volume.fast.id
  iops             = 40000
}

resource "aws_ebs_volume_copy" "gp3" {
  source_volume_id = aws_ebs_volume.fast.id
  volume_type      = "gp3"
  iops             = 4000
  throughput       = 200
}

# The usage file states two instances in it.
resource "aws_ec2_capacity_reservation" "full" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Linux/UNIX"
  instance_count    = 2
}

resource "aws_ecs_express_gateway_service" "large" {
  execution_role_arn      = "arn:aws:iam::123456789012:role/run"
  infrastructure_role_arn = "arn:aws:iam::123456789012:role/infra"
  cpu                     = "2 vCPU"
  memory                  = "4 GB"

  primary_container {
    image = "example"
  }
}

resource "aws_ecs_express_gateway_service" "small" {
  execution_role_arn      = "arn:aws:iam::123456789012:role/run"
  infrastructure_role_arn = "arn:aws:iam::123456789012:role/infra"
  cpu                     = "0.25 vCPU"
  memory                  = "0.5 GB"

  primary_container {
    image = "example"
  }
}

resource "aws_elastic_beanstalk_environment" "magnetic" {
  name                = "magnetic"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large"
  }

  setting {
    namespace = "aws:ec2:instances"
    name      = "EnableSpot"
    value     = "false"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "RootVolumeType"
    value     = "standard"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "RootVolumeSize"
    value     = "12"
  }
}

resource "aws_elastic_beanstalk_environment" "size_only" {
  name                = "size-only"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "RootVolumeSize"
    value     = "12"
  }

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "EnvironmentType"
    value     = "LoadBalanced"
  }
}

resource "aws_ami_copy" "outpost" {
  name                    = "outpost"
  source_ami_id           = "ami-0123456789abcdef0"
  source_ami_region       = "eu-central-1"
  destination_outpost_arn = "arn:aws:outposts:eu-central-1:123456789012:outpost/op-0123456789abcdef0"
}

resource "aws_imagebuilder_infrastructure_configuration" "one" {
  name                  = "one"
  instance_profile_name = "build"
  instance_types        = ["m7i.large"]
}

resource "aws_imagebuilder_image_pipeline" "container" {
  name                             = "container"
  container_recipe_arn             = "arn:aws:imagebuilder:eu-central-1:123456789012:container-recipe/app/1.0.0"
  infrastructure_configuration_arn = aws_imagebuilder_infrastructure_configuration.one.arn
}

resource "aws_ec2_fleet" "one_each" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }

    override {
      instance_type = "m7i.large"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "spot"
    total_target_capacity        = 2
    on_demand_target_capacity    = 1
  }
}

# The usage file states nothing.
resource "aws_ec2_fleet" "vcpus" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }

    override {
      instance_type = "m7i.large"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 64
    target_capacity_unit_type    = "vcpu"
  }
}

resource "aws_ec2_fleet" "spot_stated" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }

    override {
      instance_type = "m7i.large"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "spot"
    total_target_capacity        = 5
  }
}

resource "aws_spot_fleet_request" "one_each" {
  iam_fleet_role            = "arn:aws:iam::123456789012:role/fleet"
  target_capacity           = 2
  on_demand_target_capacity = 1

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = "c7i.large"
  }
}

resource "aws_spot_fleet_request" "weighted_on_demand" {
  iam_fleet_role            = "arn:aws:iam::123456789012:role/fleet"
  target_capacity           = 8
  on_demand_target_capacity = 4

  launch_specification {
    ami               = "ami-0123456789abcdef0"
    instance_type     = "c7i.large"
    weighted_capacity = "2"
  }
}

resource "aws_spot_fleet_request" "stated" {
  iam_fleet_role            = "arn:aws:iam::123456789012:role/fleet"
  target_capacity           = 4
  on_demand_target_capacity = 2

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = "c7i.large"
  }
}

resource "aws_spot_fleet_request" "unequal" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 6

  launch_specification {
    ami               = "ami-0123456789abcdef0"
    instance_type     = "m7i.large"
    weighted_capacity = "1"
  }

  launch_specification {
    ami               = "ami-0123456789abcdef0"
    instance_type     = "m7i.xlarge"
    weighted_capacity = "2"
  }
}

resource "aws_spot_fleet_request" "vcpus" {
  iam_fleet_role            = "arn:aws:iam::123456789012:role/fleet"
  target_capacity           = 16
  target_capacity_unit_type = "vcpu"

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = "c7i.large"
  }
}

resource "aws_elastic_beanstalk_environment" "many" {
  name                = "many"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "ServiceRole"
    value     = "true"
  }

  setting {
    namespace = "aws:ec2:instances"
    name      = "SupportedArchitectures"
    value     = "true"
  }

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "EnvironmentType"
    value     = "LoadBalanced"
  }

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "LoadBalancerType"
    value     = "application"
  }

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large"
  }
}
