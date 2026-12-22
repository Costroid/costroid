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

resource "aws_codebuild_fleet" "small" {
  name             = "small"
  environment_type = "LINUX_CONTAINER"
  compute_type     = "BUILD_GENERAL1_SMALL"
  base_capacity    = 2
}

resource "aws_codebuild_fleet" "large" {
  name             = "large"
  environment_type = "LINUX_EC2"
  compute_type     = "BUILD_GENERAL1_LARGE"
  base_capacity    = 1
}

resource "aws_codebuild_fleet" "arm" {
  name             = "arm"
  environment_type = "ARM_CONTAINER"
  compute_type     = "BUILD_GENERAL1_MEDIUM"
  base_capacity    = 3
}

resource "aws_codebuild_fleet" "arm_host" {
  name             = "arm_host"
  environment_type = "ARM_EC2"
  compute_type     = "BUILD_GENERAL1_SMALL"
  base_capacity    = 1
}

resource "aws_codebuild_fleet" "gpu" {
  name             = "gpu"
  environment_type = "LINUX_GPU_CONTAINER"
  compute_type     = "BUILD_GENERAL1_SMALL"
  base_capacity    = 1
}

resource "aws_codebuild_fleet" "windows" {
  name             = "windows"
  environment_type = "WINDOWS_SERVER_2022_CONTAINER"
  compute_type     = "BUILD_GENERAL1_MEDIUM"
  base_capacity    = 1
}

resource "aws_codebuild_fleet" "windows_2019" {
  name             = "windows_2019"
  environment_type = "WINDOWS_SERVER_2019_CONTAINER"
  compute_type     = "BUILD_GENERAL1_LARGE"
  base_capacity    = 1
}

resource "aws_codebuild_fleet" "mac" {
  name             = "mac"
  environment_type = "MAC_ARM"
  compute_type     = "BUILD_GENERAL1_MEDIUM"
  base_capacity    = 1
}

# AWS keeps no Windows machine of this size ready, so the price list has none.
resource "aws_codebuild_fleet" "windows_small" {
  name             = "windows_small"
  environment_type = "WINDOWS_CONTAINER"
  compute_type     = "BUILD_GENERAL1_SMALL"
  base_capacity    = 1
}

# The attributes name a machine of the price list.
resource "aws_codebuild_fleet" "exact" {
  name             = "exact"
  environment_type = "LINUX_CONTAINER"
  compute_type     = "ATTRIBUTE_BASED_COMPUTE"
  base_capacity    = 2

  compute_configuration {
    vcpu         = 36
    memory       = 72
    machine_type = "GENERAL"
  }
}

resource "aws_codebuild_fleet" "fast_disk" {
  name             = "fast_disk"
  environment_type = "LINUX_CONTAINER"
  compute_type     = "ATTRIBUTE_BASED_COMPUTE"
  base_capacity    = 1

  compute_configuration {
    vcpu         = 72
    memory       = 144
    machine_type = "NVME"
  }
}

resource "aws_codebuild_fleet" "gpu_exact" {
  name             = "gpu_exact"
  environment_type = "LINUX_GPU_CONTAINER"
  compute_type     = "ATTRIBUTE_BASED_COMPUTE"
  base_capacity    = 1

  compute_configuration {
    vcpu   = 4
    memory = 16
  }
}

resource "aws_codebuild_fleet" "mac_exact" {
  name             = "mac_exact"
  environment_type = "MAC_ARM"
  compute_type     = "ATTRIBUTE_BASED_COMPUTE"
  base_capacity    = 1

  compute_configuration {
    vcpu         = 8
    memory       = 24
    machine_type = "GENERAL"
  }
}

resource "aws_codebuild_fleet" "windows_exact" {
  name             = "windows_exact"
  environment_type = "WINDOWS_EC2"
  compute_type     = "ATTRIBUTE_BASED_COMPUTE"
  base_capacity    = 1

  compute_configuration {
    vcpu         = 4
    memory       = 8
    machine_type = "GENERAL"
  }
}

# No machine has these attributes. The usage file states which one CodeBuild picks.
resource "aws_codebuild_fleet" "near" {
  name             = "near"
  environment_type = "LINUX_CONTAINER"
  compute_type     = "ATTRIBUTE_BASED_COMPUTE"
  base_capacity    = 1

  compute_configuration {
    vcpu         = 20
    memory       = 40
    machine_type = "GENERAL"
  }
}

# No machine has these attributes, and nobody states the one CodeBuild picks.
resource "aws_codebuild_fleet" "near_unstated" {
  name             = "near_unstated"
  environment_type = "ARM_CONTAINER"
  compute_type     = "ATTRIBUTE_BASED_COMPUTE"
  base_capacity    = 1

  compute_configuration {
    vcpu         = 6
    memory       = 12
    machine_type = "GENERAL"
  }
}

resource "aws_codebuild_fleet" "custom" {
  name             = "custom"
  environment_type = "LINUX_EC2"
  compute_type     = "CUSTOM_INSTANCE_TYPE"
  base_capacity    = 1

  compute_configuration {
    instance_type = "m7i.2xlarge"
    disk          = 100
  }
}

resource "aws_codebuild_fleet" "custom_arm" {
  name             = "custom_arm"
  environment_type = "ARM_EC2"
  compute_type     = "CUSTOM_INSTANCE_TYPE"
  base_capacity    = 2

  compute_configuration {
    instance_type = "c7g.2xlarge"
  }
}

resource "aws_codebuild_fleet" "custom_windows" {
  name             = "custom_windows"
  environment_type = "WINDOWS_EC2"
  compute_type     = "CUSTOM_INSTANCE_TYPE"
  base_capacity    = 1

  compute_configuration {
    instance_type = "m7i.2xlarge"
  }
}

# The usage file states how many machines it has on average.
resource "aws_codebuild_fleet" "scales" {
  name              = "scales"
  environment_type  = "LINUX_CONTAINER"
  compute_type      = "BUILD_GENERAL1_SMALL"
  base_capacity     = 1
  overflow_behavior = "QUEUE"

  scaling_configuration {
    max_capacity = 6
    scaling_type = "TARGET_TRACKING_SCALING"

    target_tracking_scaling_configs {
      metric_type  = "FLEET_UTILIZATION_RATE"
      target_value = 80
    }
  }
}

resource "aws_codebuild_fleet" "scales_unstated" {
  name              = "scales_unstated"
  environment_type  = "LINUX_CONTAINER"
  compute_type      = "BUILD_GENERAL1_SMALL"
  base_capacity     = 1
  overflow_behavior = "ON_DEMAND"

  scaling_configuration {
    max_capacity = 6
    scaling_type = "TARGET_TRACKING_SCALING"

    target_tracking_scaling_configs {
      metric_type  = "FLEET_UTILIZATION_RATE"
      target_value = 80
    }
  }
}

# Its builds run on the fleet, which has the price.
resource "aws_codebuild_project" "app" {
  name         = "app"
  service_role = "arn:aws:iam::123456789012:role/build"

  artifacts {
    type = "NO_ARTIFACTS"
  }

  environment {
    compute_type = "BUILD_GENERAL1_SMALL"
    image        = "example"
    type         = "LINUX_CONTAINER"

    fleet {
      fleet_arn = aws_codebuild_fleet.small.arn
    }
  }

  source {
    type     = "GITHUB"
    location = "https://github.com/example/app.git"
  }
}
