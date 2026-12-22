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

# Values that no plan knows before the apply.
resource "terraform_data" "later" {
  input = "later"
}

resource "aws_glue_job" "later" {
  name              = "later"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "5.0"
  worker_type       = terraform_data.later.output
  number_of_workers = 5
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "version" {
  name              = "version"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = terraform_data.later.output
  worker_type       = "G.1X"
  number_of_workers = 5
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "class" {
  name              = "class"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "5.0"
  worker_type       = "G.1X"
  number_of_workers = 5
  execution_class   = terraform_data.later.output
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "kind" {
  name         = "kind"
  role_arn     = "arn:aws:iam::123456789012:role/glue"
  max_capacity = 1
  command {
    name            = terraform_data.later.output
    script_location = "s3://example/job.py"
  }
}

# No size at all, and a size without the minutes it runs.
resource "aws_glue_job" "sizeless" {
  name     = "sizeless"
  role_arn = "arn:aws:iam::123456789012:role/glue"
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "quarter" {
  name              = "quarter"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "5.0"
  worker_type       = "G.025X"
  number_of_workers = 2
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "unstated" {
  name              = "unstated"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "5.0"
  worker_type       = "G.1X"
  number_of_workers = 5
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_athena_workgroup" "later" {
  name = "later"

  configuration {
    engine_version {
      selected_engine_version = terraform_data.later.output
    }
  }
}

resource "aws_cognito_user_pool" "later" {
  name           = "later"
  user_pool_tier = terraform_data.later.output
}

resource "aws_cognito_user_pool" "guarded" {
  name           = "guarded"
  user_pool_tier = "LITE"

  user_pool_add_ons {
    advanced_security_mode = terraform_data.later.output
  }
}

resource "aws_acmpca_certificate_authority" "later" {
  type       = "ROOT"
  usage_mode = terraform_data.later.output

  certificate_authority_configuration {
    key_algorithm     = "RSA_4096"
    signing_algorithm = "SHA512WITHRSA"

    subject {
      common_name = "later.example.com"
    }
  }
}

resource "aws_acmpca_certificate_authority" "asked" {
  type = "ROOT"
  revocation_configuration {
    ocsp_configuration {
      enabled = terraform_data.later.output == "yes"
    }
  }

  certificate_authority_configuration {
    key_algorithm     = "RSA_4096"
    signing_algorithm = "SHA512WITHRSA"

    subject {
      common_name = "asked.example.com"
    }
  }
}
