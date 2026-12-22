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

# Its output is not known until the apply, and neither is what hangs on it.
resource "terraform_data" "late" {
  input = "late"
}

resource "aws_ec2_host" "type" {
  availability_zone = "eu-central-1a"
  instance_type     = terraform_data.late.output == "x" ? "m7i.large" : "m7i.xlarge"
}

resource "aws_ec2_capacity_reservation" "type" {
  availability_zone = "eu-central-1a"
  instance_type     = terraform_data.late.output == "x" ? "m7i.large" : "m7i.xlarge"
  instance_platform = "Linux/UNIX"
  instance_count    = 3
}

resource "aws_ec2_capacity_reservation" "platform" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = terraform_data.late.output == "x" ? "Linux/UNIX" : "Windows"
  instance_count    = 3
}

resource "aws_ec2_capacity_reservation" "count" {
  availability_zone = "eu-central-1a"
  instance_type     = "m7i.large"
  instance_platform = "Linux/UNIX"
  instance_count    = terraform_data.late.output == "x" ? 1 : 2
}

resource "aws_elastic_beanstalk_environment" "size" {
  name                = "size"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:autoscaling:asg"
    name      = "MinSize"
    value     = terraform_data.late.output == "x" ? "1" : "2"
  }

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large"
  }
}

resource "aws_elastic_beanstalk_environment" "type" {
  name                = "type"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:autoscaling:asg"
    name      = "MinSize"
    value     = "1"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name      = "InstanceType"
    value     = terraform_data.late.output == "x" ? "m7i.large" : "m7i.xlarge"
  }
}

resource "aws_elastic_beanstalk_environment" "balancer" {
  name                = "balancer"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large"
  }

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "LoadBalancerType"
    value     = terraform_data.late.output == "x" ? "classic" : "network"
  }
}

resource "aws_batch_compute_environment" "kind" {
  name = "kind"
  type = "MANAGED"

  compute_resources {
    type               = "EC2"
    max_vcpus          = 64
    min_vcpus          = 0
    instance_type      = [terraform_data.late.output == "x" ? "c7i.large" : "m7g.large"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]
  }
}

resource "aws_launch_template" "app" {
  name          = "app"
  image_id      = "ami-0123456789abcdef0"
  instance_type = "m7g.xlarge"
}

resource "aws_ec2_fleet" "type" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version            = "1"
    }

    override {
      instance_type = terraform_data.late.output == "x" ? "m7i.large" : "m7i.xlarge"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 2
  }
}

resource "aws_ec2_fleet" "count" {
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
    total_target_capacity        = terraform_data.late.output == "x" ? 1 : 2
  }
}

resource "aws_spot_fleet_request" "type" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 2

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = terraform_data.late.output == "x" ? "c7i.large" : "m7g.large"
  }
}

resource "aws_spot_fleet_request" "count" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = terraform_data.late.output == "x" ? 1 : 2

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = "c7i.large"
  }
}

resource "aws_ecs_express_gateway_service" "cpu" {
  execution_role_arn      = "arn:aws:iam::123456789012:role/run"
  infrastructure_role_arn = "arn:aws:iam::123456789012:role/infra"
  cpu                     = terraform_data.late.output == "x" ? "256" : "512"
  memory                  = "2048"

  primary_container {
    image = "example"
  }
}

resource "aws_ebs_volume" "late" {
  availability_zone = "eu-central-1a"
  size              = 40
  type              = terraform_data.late.output == "x" ? "gp3" : "gp2"
}

resource "aws_ebs_volume_copy" "source" {
  source_volume_id = aws_ebs_volume.late.id
}

resource "aws_ebs_volume_copy" "type" {
  source_volume_id = "vol-0123456789abcdef0"
  volume_type      = terraform_data.late.output == "x" ? "gp3" : "gp2"
  size             = 10
}

resource "aws_ebs_volume_copy" "nothing" {
  source_volume_id = "vol-0123456789abcdef0"
}

resource "aws_ebs_snapshot_import" "tier" {
  storage_tier = terraform_data.late.output == "x" ? "archive" : "standard"

  disk_container {
    format = "VHD"

    user_bucket {
      s3_bucket = "disks"
      s3_key    = "disk.vhd"
    }
  }
}

resource "aws_imagebuilder_infrastructure_configuration" "late" {
  name                  = "late"
  instance_profile_name = "build"
  instance_types        = [terraform_data.late.output == "x" ? "m7i.large" : "m7i.xlarge"]
}

resource "aws_imagebuilder_image" "late" {
  image_recipe_arn                 = "arn:aws:imagebuilder:eu-central-1:123456789012:image-recipe/app/1.0.0"
  infrastructure_configuration_arn = aws_imagebuilder_infrastructure_configuration.late.arn
}

resource "aws_ami_copy" "region" {
  name              = "region"
  source_ami_id     = "ami-0123456789abcdef0"
  source_ami_region = terraform_data.late.output == "x" ? "us-east-1" : "eu-central-1"
}

resource "aws_lambda_capacity_provider" "late" {
  name = "late"

  instance_requirements = [{
    allowed_instance_types  = [terraform_data.late.output == "x" ? "m7i.large" : "m7i.xlarge"]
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

resource "aws_ami_from_instance" "app" {
  name               = "app"
  source_instance_id = "i-0123456789abcdef0"
}

resource "aws_ec2_network_insights_access_scope" "internet" {
  match_paths {
    source {
      resource_statement {
        resource_types = ["AWS::EC2::InternetGateway"]
      }
    }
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

resource "aws_lambdaweb_function" "site" {
  function_name = "site"
}

resource "aws_elastic_beanstalk_environment" "sharing" {
  name                = "sharing"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large"
  }

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "LoadBalancerIsShared"
    value     = terraform_data.late.output == "x" ? "true" : "false"
  }
}

resource "aws_imagebuilder_image_pipeline" "late" {
  name                             = "late"
  image_recipe_arn                 = "arn:aws:imagebuilder:eu-central-1:123456789012:image-recipe/app/1.0.0"
  infrastructure_configuration_arn = aws_imagebuilder_infrastructure_configuration.late.arn
}

resource "aws_elastic_beanstalk_environment" "shape" {
  name                = "shape"
  application         = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:elasticbeanstalk:environment"
    name      = "EnvironmentType"
    value     = terraform_data.late.output == "x" ? "SingleInstance" : "LoadBalanced"
  }

  setting {
    namespace = "aws:ec2:instances"
    name      = "InstanceTypes"
    value     = "m7g.large"
  }
}
