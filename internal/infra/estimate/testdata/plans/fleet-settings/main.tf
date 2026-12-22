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

# Its platform, named by ARN, runs Windows.
resource "aws_elastic_beanstalk_environment" "windows" {
  name = "windows"
  application = "shop"
  platform_arn = "arn:aws:elasticbeanstalk:eu-central-1::platform/IIS 10.0 running on 64bit Windows Server 2022/2.15.0"

  setting {
    namespace = "aws:ec2:instances"
    name = "InstanceTypes"
    value = "m7i.large"
  }

  setting {
    namespace = "aws:autoscaling:asg"
    name = "MinSize"
    value = "2"
  }
}

# Variables of the application have the names of the environment's own settings.
resource "aws_elastic_beanstalk_environment" "namesakes" {
  name = "namesakes"
  application = "shop"
  solution_stack_name = "64bit Amazon Linux 2023 v4.3.0 running Python 3.13"

  setting {
    namespace = "aws:elasticbeanstalk:application:environment"
    name = "MinSize"
    value = "9"
  }

  setting {
    namespace = "aws:autoscaling:asg"
    name = "MinSize"
    value = "2"
  }

  setting {
    namespace = "aws:elasticbeanstalk:application:environment"
    name = "InstanceType"
    value = "large"
  }

  setting {
    namespace = "aws:autoscaling:launchconfiguration"
    name = "InstanceType"
    value = "m7i.large"
  }

  setting {
    namespace = "aws:elasticbeanstalk:application:environment"
    name = "EnvironmentType"
    value = "SingleInstance"
  }
}

resource "aws_launch_template" "app" {
  name = "app"
  image_id = "ami-0123456789abcdef0"
  instance_type = "m7g.xlarge"
}

# One type has a weight and the other has none, and the usage file states only the type.
resource "aws_ec2_fleet" "half_weighted" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.app.id
      version = "1"
    }

    override {
      instance_type = "m7i.large"
      weighted_capacity = 2
    }

    override {
      instance_type = "m7i.xlarge"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity = 8
  }
}
