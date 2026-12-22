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

# SFTP alone, on S3.
resource "aws_transfer_server" "default" {}

# Three protocols, each with its hours, and a store on EFS.
resource "aws_transfer_server" "several" {
  domain                 = "EFS"
  protocols              = ["FTP", "FTPS", "SFTP"]
  certificate            = "arn:aws:acm:eu-central-1:123456789012:certificate/00000000-0000-0000-0000-000000000000"
  endpoint_type          = "VPC"
  identity_provider_type = "AWS_LAMBDA"
  function               = "arn:aws:lambda:eu-central-1:123456789012:function:sign-in"

  endpoint_details {
    subnet_ids = ["subnet-0123456789abcdef0"]
    vpc_id     = "vpc-0123456789abcdef0"
  }
}

# AS2 alone takes no files over the other protocols.
resource "aws_transfer_server" "as2" {
  protocols              = ["AS2"]
  endpoint_type          = "VPC"
  identity_provider_type = "SERVICE_MANAGED"

  endpoint_details {
    subnet_ids = ["subnet-0123456789abcdef0"]
    vpc_id     = "vpc-0123456789abcdef0"
  }
}

resource "aws_transfer_user" "app" {
  server_id = aws_transfer_server.default.id
  user_name = "app"
  role      = "arn:aws:iam::123456789012:role/files"
}

resource "aws_transfer_connector" "partner" {
  access_role = "arn:aws:iam::123456789012:role/files"
  url         = "sftp://files.example.com"

  sftp_config {
    trusted_host_keys = ["ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAAAgQ"]
    user_secret_id    = "partner"
  }
}

resource "aws_transfer_connector" "orders" {
  access_role = "arn:aws:iam::123456789012:role/files"
  url         = "https://as2.example.com"

  as2_config {
    compression           = "DISABLED"
    encryption_algorithm  = "AES256_CBC"
    local_profile_id      = "p-00000000000000001"
    mdn_response          = "SYNC"
    mdn_signing_algorithm = "SHA256"
    partner_profile_id    = "p-00000000000000002"
    signing_algorithm     = "SHA256"
  }
}

# One unit when the plan states none.
resource "aws_transfer_web_app" "one" {
  identity_provider_details {
    identity_center_config {
      instance_arn = "arn:aws:sso:::instance/ssoins-0000000000000000"
      role         = "arn:aws:iam::123456789012:role/files"
    }
  }
}

resource "aws_transfer_web_app" "three" {
  identity_provider_details {
    identity_center_config {
      instance_arn = "arn:aws:sso:::instance/ssoins-0000000000000000"
      role         = "arn:aws:iam::123456789012:role/files"
    }
  }

  web_app_units = [{ provisioned = 3 }]
}

resource "aws_transfer_workflow" "decrypt" {
  steps {
    type = "DECRYPT"
    decrypt_step_details {
      type = "PGP"
      destination_file_location {
        s3_file_location {
          bucket = "clear"
          key    = "in/"
        }
      }
    }
  }
}

resource "aws_transfer_workflow" "delete" {
  steps {
    type = "DELETE"
    delete_step_details {
      name = "tidy"
    }
  }
}

resource "terraform_data" "word" {}

resource "aws_transfer_server" "later" {
  protocols = [terraform_data.word.id]
}
