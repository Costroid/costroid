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

resource "aws_sagemaker_domain" "team" {
  domain_name = "team"
  auth_mode   = "IAM"
  vpc_id      = "vpc-0123456789abcdef0"
  subnet_ids  = ["subnet-0123456789abcdef0"]

  default_user_settings {
    execution_role = "arn:aws:iam::123456789012:role/sagemaker"
  }

  domain_settings {
    r_studio_server_pro_domain_settings {
      domain_execution_role_arn = "arn:aws:iam::123456789012:role/sagemaker"
    }
  }
}

resource "aws_sagemaker_domain" "bare" {
  domain_name = "bare"
  auth_mode   = "IAM"
  vpc_id      = "vpc-0123456789abcdef0"
  subnet_ids  = ["subnet-0123456789abcdef0"]

  default_user_settings {
    execution_role = "arn:aws:iam::123456789012:role/sagemaker"
  }
}

resource "aws_sagemaker_user_profile" "ada" {
  domain_id         = aws_sagemaker_domain.team.id
  user_profile_name = "ada"
}

resource "aws_sagemaker_space" "lab" {
  domain_id  = aws_sagemaker_domain.team.id
  space_name = "lab"

  ownership_settings {
    owner_user_profile_name = aws_sagemaker_user_profile.ada.user_profile_name
  }

  space_sharing_settings {
    sharing_type = "Private"
  }

  space_settings {
    app_type = "JupyterLab"

    space_storage_settings {
      ebs_storage_settings {
        ebs_volume_size_in_gb = 60
      }
    }
  }
}

resource "aws_sagemaker_space" "bare" {
  domain_id  = aws_sagemaker_domain.team.id
  space_name = "bare"
}

# Every hour of the month.
resource "aws_sagemaker_app" "lab" {
  domain_id = aws_sagemaker_domain.team.id
  space_name = aws_sagemaker_space.lab.space_name
  app_name  = "lab"
  app_type  = "JupyterLab"

  resource_spec {
    instance_type = "ml.m7i.large"
  }
}

# The usage file states the hours.
resource "aws_sagemaker_app" "editor" {
  domain_id = aws_sagemaker_domain.team.id
  space_name = aws_sagemaker_space.lab.space_name
  app_name  = "editor"
  app_type  = "CodeEditor"

  resource_spec {
    instance_type = "ml.t3.medium"
  }
}

# An app of Studio Classic.
resource "aws_sagemaker_app" "kernel" {
  domain_id = aws_sagemaker_domain.team.id
  user_profile_name = aws_sagemaker_user_profile.ada.user_profile_name
  app_name  = "kernel"
  app_type  = "KernelGateway"

  resource_spec {
    instance_type = "ml.g5.xlarge"
  }
}

# A session of RStudio.
resource "aws_sagemaker_app" "session" {
  domain_id = aws_sagemaker_domain.team.id
  user_profile_name = aws_sagemaker_user_profile.ada.user_profile_name
  app_name  = "session"
  app_type  = "RSessionGateway"

  resource_spec {
    instance_type = "ml.m5.large"
  }
}

# The small RStudio server costs nothing.
resource "aws_sagemaker_app" "server" {
  domain_id = aws_sagemaker_domain.team.id
  user_profile_name = aws_sagemaker_user_profile.ada.user_profile_name
  app_name  = "server"
  app_type  = "RStudioServerPro"

  resource_spec {
    instance_type = "ml.t3.medium"
  }
}

# A larger one is billed.
resource "aws_sagemaker_app" "big_server" {
  domain_id = aws_sagemaker_domain.team.id
  user_profile_name = aws_sagemaker_user_profile.ada.user_profile_name
  app_name  = "big_server"
  app_type  = "RStudioServerPro"

  resource_spec {
    instance_type = "ml.c5.4xlarge"
  }
}

# It runs on an instance of the system.
resource "aws_sagemaker_app" "system" {
  domain_id = aws_sagemaker_domain.team.id
  user_profile_name = aws_sagemaker_user_profile.ada.user_profile_name
  app_name  = "system"
  app_type  = "JupyterServer"

  resource_spec {
    instance_type = "system"
  }
}

# It takes the default of its space.
resource "aws_sagemaker_app" "unstated" {
  domain_id = aws_sagemaker_domain.team.id
  space_name = aws_sagemaker_space.lab.space_name
  app_name  = "unstated"
  app_type  = "JupyterLab"
}

resource "terraform_data" "word" {}

# Its configuration is not in the plan.
resource "aws_sagemaker_endpoint" "elsewhere" {
  name                 = "elsewhere"
  endpoint_config_name = "made-elsewhere"
}

resource "aws_sagemaker_notebook_instance" "later" {
  name          = "later"
  role_arn      = "arn:aws:iam::123456789012:role/sagemaker"
  instance_type = terraform_data.word.id
}
