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

resource "aws_elastic_beanstalk_environment" "web" {
  name                = "web"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:autoscaling:asg"
    name      = "MinSize"
    value     = "2"
  }

  setting {
    namespace = "aws:autoscaling:asg"
    name      = "MaxSize"
    value     = "6"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "InstanceType"
    value     = "m7i.large"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "RootVolumeType"
    value     = "gp3"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "RootVolumeSize"
    value     = "30"
  }

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "LoadBalancerType"
    value     = "application"
  }
}

# It states no size and no load balancer, so AWS starts one instance behind a classic one.
resource "aws_elastic_beanstalk_environment" "classic" {
  name                = "classic"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large, m7g.xlarge"
  }
}

resource "aws_elastic_beanstalk_environment" "single" {
  name                = "single"
  application         = "shop"
  solution_stack_name = "64bit Windows Server 2022 v2.15.0 running IIS 10.0"

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "EnvironmentType"
    value     = "SingleInstance"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "InstanceType"
    value     = "m7i.large"
  }

  setting {
    namespace = "aws:autoscaling:asg"
    name      = "MinSize"
    value     = "3"
  }
}

resource "aws_elastic_beanstalk_environment" "worker" {
  name                = "worker"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"
  tier                = "Worker"

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large"
  }

  setting {
    namespace = "aws:ec2:instances"
    name      = "EnableSpot"
    value     = "true"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "RootVolumeType"
    value     = "io1"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "RootVolumeSize"
    value     = "20"
  }
}

resource "aws_elastic_beanstalk_environment" "shared" {
  name         = "shared"
  application  = "shop"
  platform_arn = "arn:aws:elasticbeanstalk:eu-central-1::platform/Python 3.13 running on 64bit Amazon Linux 2023/4.3.0"

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large"
  }

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "LoadBalancerType"
    value     = "application"
  }

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "LoadBalancerIsShared"
    value     = "true"
  }
}

# The usage file states its instances.
resource "aws_elastic_beanstalk_environment" "network" {
  name          = "network"
  application   = "shop"
  template_name = "saved"

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "LoadBalancerType"
    value     = "network"
  }

  setting {
    namespace = "aws:autoscaling:asg"
    name      = "MinSize"
    value     = "1"
  }
}

resource "aws_elastic_beanstalk_environment" "paused" {
  name                = "paused"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:autoscaling:asg"
    name      = "MinSize"
    value     = "0"
  }

  setting {
    namespace = "aws:autoscaling:asg"
    name      = "MaxSize"
    value     = "0"
  }

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large"
  }
}

resource "aws_batch_compute_environment" "ec2" {
  name = "ec2"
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

# It lists families, and the usage file states the type.
resource "aws_batch_compute_environment" "spot" {
  name = "spot"
  type = "MANAGED"

  compute_resources {
    type               = "SPOT"
    max_vcpus          = 64
    min_vcpus          = 4
    instance_type      = ["m7g", "c7g"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]
  }
}

resource "aws_batch_compute_environment" "fargate" {
  name = "fargate"
  type = "MANAGED"

  compute_resources {
    type               = "FARGATE"
    max_vcpus          = 64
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

resource "aws_batch_compute_environment" "own" {
  name         = "own"
  type         = "UNMANAGED"
  service_role = "arn:aws:iam::123456789012:role/batch"
}

resource "aws_launch_template" "app" {
  name          = "app"
  image_id      = "ami-0123456789abcdef0"
  instance_type = "m7g.xlarge"
}

resource "aws_ec2_fleet" "template" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 3
  }
}

# Ten units, two of them On-Demand, at four units an instance.
resource "aws_ec2_fleet" "spot" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }

    override {
      instance_type     = "m7i.large"
      weighted_capacity = 4
      max_price         = "0.05"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "spot"
    total_target_capacity        = 10
    on_demand_target_capacity    = 2
  }
}

# The usage file states the type.
resource "aws_ec2_fleet" "several" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }

    override {
      instance_type = "m7i.large"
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

# Its types have different weights, so the usage file states the instances.
resource "aws_ec2_fleet" "weights" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }

    override {
      instance_type     = "m7i.large"
      weighted_capacity = 1
    }

    override {
      instance_type     = "m7i.xlarge"
      weighted_capacity = 2
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 12
    spot_target_capacity         = 4
  }
}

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

resource "aws_spot_fleet_request" "one" {
  iam_fleet_role            = "arn:aws:iam::123456789012:role/fleet"
  target_capacity           = 5
  spot_price                = "0.05"
  on_demand_target_capacity = 1

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = "c7i.large"
  }
}

resource "aws_spot_fleet_request" "weighted" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 9

  launch_specification {
    ami               = "ami-0123456789abcdef0"
    instance_type     = "m7g.large"
    weighted_capacity = "2"
  }
}

resource "aws_spot_fleet_request" "templates" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 4

  launch_template_config {
    launch_template_specification {
      id      = aws_launch_template.app.id
      version = "1"
    }
  }
}

resource "aws_spot_fleet_request" "overrides" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 4

  launch_template_config {
    launch_template_specification {
      id      = aws_launch_template.app.id
      version = "1"
    }

    overrides {
      instance_type     = "c7i.xlarge"
      weighted_capacity = 2
    }
  }
}

# It states no size, so it has a quarter of a vCPU and half a gigabyte.
resource "aws_ecs_express_gateway_service" "plain" {
  execution_role_arn      = "arn:aws:iam::123456789012:role/run"
  infrastructure_role_arn = "arn:aws:iam::123456789012:role/infra"

  primary_container {
    image = "example"
  }
}

resource "aws_ecs_express_gateway_service" "sized" {
  execution_role_arn      = "arn:aws:iam::123456789012:role/run"
  infrastructure_role_arn = "arn:aws:iam::123456789012:role/infra"
  cpu                     = "1024"
  memory                  = "2048"
  cpu_architecture        = "ARM64"

  scaling_target = [{
    auto_scaling_metric       = "AVERAGE_CPU"
    auto_scaling_target_value = 60
    min_task_count            = 3
    max_task_count            = 9
  }]

  primary_container {
    image = "example"
  }
}

resource "aws_ecs_express_gateway_service" "stated" {
  execution_role_arn      = "arn:aws:iam::123456789012:role/run"
  infrastructure_role_arn = "arn:aws:iam::123456789012:role/infra"
  cpu                     = "0.5 vCPU"
  memory                  = "1 GB"

  primary_container {
    image = "example"
  }
}

resource "aws_lambda_capacity_provider" "one" {
  name = "one"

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
    subnet_ids         = ["subnet-0123456789abcdef0"]
  }
}

resource "aws_lambda_capacity_provider" "any" {
  name = "any"

  permissions_config {
    capacity_provider_operator_role_arn = "arn:aws:iam::123456789012:role/lambda"
  }

  vpc_config {
    security_group_ids = ["sg-0123456789abcdef0"]
    subnet_ids         = ["subnet-0123456789abcdef0"]
  }
}

resource "aws_lambdamicrovms_image" "arm" {
  name           = "arm"
  base_image_arn = "arn:aws:lambda:eu-central-1::microvm-image/base"
  build_role_arn = "arn:aws:iam::123456789012:role/build"

  code_artifact {
    uri = "s3://code/app.zip"
  }

  cpu_configuration {
    architecture = "ARM_64"
  }
}

resource "aws_lambdamicrovms_microvm" "arm" {
  image_arn = aws_lambdamicrovms_image.arm.arn
}

resource "aws_lambdamicrovms_microvm" "x86" {
  image_arn = "arn:aws:lambda:eu-central-1:123456789012:microvm-image/x86"
}

resource "aws_lambdaweb_function" "site" {
  function_name = "site"
}

resource "aws_imagebuilder_infrastructure_configuration" "one" {
  name                  = "one"
  instance_profile_name = "build"
  instance_types        = ["m7i.large"]
}

resource "aws_imagebuilder_infrastructure_configuration" "any" {
  name                  = "any"
  instance_profile_name = "build"
}

resource "aws_imagebuilder_image" "app" {
  image_recipe_arn                 = "arn:aws:imagebuilder:eu-central-1:123456789012:image-recipe/app/1.0.0"
  infrastructure_configuration_arn = aws_imagebuilder_infrastructure_configuration.one.arn
}

resource "aws_imagebuilder_image_pipeline" "app" {
  name                             = "app"
  image_recipe_arn                 = "arn:aws:imagebuilder:eu-central-1:123456789012:image-recipe/app/1.0.0"
  infrastructure_configuration_arn = aws_imagebuilder_infrastructure_configuration.any.arn
}

resource "aws_imagebuilder_image" "container" {
  container_recipe_arn             = "arn:aws:imagebuilder:eu-central-1:123456789012:container-recipe/app/1.0.0"
  infrastructure_configuration_arn = aws_imagebuilder_infrastructure_configuration.one.arn
}
