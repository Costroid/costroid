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

resource "aws_apprunner_connection" "github" {
  connection_name = "github"
  provider_type   = "GITHUB"
}

resource "aws_apprunner_auto_scaling_configuration_version" "ready" {
  auto_scaling_configuration_name = "ready"
  min_size                        = 3
  max_size                        = 10
}

resource "aws_apprunner_auto_scaling_configuration_version" "plain" {
  auto_scaling_configuration_name = "plain"
}

# One instance of 1 vCPU and 2 GB, and automatic deployments.
resource "aws_apprunner_service" "default" {
  service_name = "default"

  source_configuration {
    image_repository {
      image_identifier      = "123456789012.dkr.ecr.eu-central-1.amazonaws.com/web:1"
      image_repository_type = "ECR"
    }
  }
}

# Three instances are kept ready.
resource "aws_apprunner_service" "ready" {
  service_name = "ready"
  auto_scaling_configuration_arn = aws_apprunner_auto_scaling_configuration_version.ready.arn

  source_configuration {
    auto_deployments_enabled = false

    image_repository {
      image_identifier      = "123456789012.dkr.ecr.eu-central-1.amazonaws.com/web:1"
      image_repository_type = "ECR"
    }
  }

  instance_configuration {
    cpu    = "2 vCPU"
    memory = "4 GB"
  }
}

# Its configuration states no minimum.
resource "aws_apprunner_service" "plain" {
  service_name = "plain"
  auto_scaling_configuration_arn = aws_apprunner_auto_scaling_configuration_version.plain.arn

  source_configuration {
    auto_deployments_enabled = false

    image_repository {
      image_identifier      = "123456789012.dkr.ecr.eu-central-1.amazonaws.com/web:1"
      image_repository_type = "ECR"
    }
  }

  instance_configuration {
    cpu    = "0.25 vCPU"
    memory = "0.5 GB"
  }
}

# Built from source code.
resource "aws_apprunner_service" "source" {
  service_name = "source"

  source_configuration {
    authentication_configuration {
      connection_arn = aws_apprunner_connection.github.arn
    }

    code_repository {
      repository_url = "https://example.com/web"

      code_configuration {
        configuration_source = "REPOSITORY"
      }

      source_code_version {
        type  = "BRANCH"
        value = "main"
      }
    }
  }

  instance_configuration {
    cpu    = "512"
    memory = "1024"
  }
}

# Its configuration is not in the plan.
resource "aws_apprunner_service" "elsewhere" {
  service_name = "elsewhere"
  auto_scaling_configuration_arn = "arn:aws:apprunner:eu-central-1:123456789012:autoscalingconfiguration/shared/1/0123456789abcdef0123456789abcdef"

  source_configuration {
    auto_deployments_enabled = false

    image_repository {
      image_identifier      = "123456789012.dkr.ecr.eu-central-1.amazonaws.com/web:1"
      image_repository_type = "ECR"
    }
  }
}
