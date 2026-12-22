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

resource "aws_glue_job" "spark" {
  name              = "spark"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "5.0"
  worker_type       = "G.2X"
  number_of_workers = 5
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "spare" {
  name              = "spare"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "5.0"
  worker_type       = "G.1X"
  number_of_workers = 10
  execution_class   = "FLEX"
  command {
    name            = "glueetl"
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "memory" {
  name              = "memory"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "5.0"
  worker_type       = "R.4X"
  number_of_workers = 3
  command {
    script_location = "s3://example/job.py"
  }
}

# Glue 6.0 has prices of its own.
resource "aws_glue_job" "sixth" {
  name              = "sixth"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "6.0"
  worker_type       = "G.4X"
  number_of_workers = 4
  default_arguments = { "--enable-auto-scaling" = "true" }
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "sixth_spare" {
  name              = "sixth_spare"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "6.0"
  worker_type       = "G.8X"
  number_of_workers = 2
  execution_class   = "FLEX"
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "sixth_memory" {
  name              = "sixth_memory"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "6.0"
  worker_type       = "R.1X"
  number_of_workers = 6
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "scaled" {
  name              = "scaled"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "5.0"
  worker_type       = "G.1X"
  number_of_workers = 20
  default_arguments = { "--enable-auto-scaling" = "true" }
  command {
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "shell" {
  name         = "shell"
  role_arn     = "arn:aws:iam::123456789012:role/glue"
  max_capacity = 0.0625
  command {
    name            = "pythonshell"
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_job" "ray" {
  name              = "ray"
  role_arn          = "arn:aws:iam::123456789012:role/glue"
  glue_version      = "4.0"
  worker_type       = "Z.2X"
  number_of_workers = 2
  command {
    name            = "glueray"
    script_location = "s3://example/job.py"
  }
}

resource "aws_glue_crawler" "raw" {
  name          = "raw"
  role          = "arn:aws:iam::123456789012:role/glue"
  database_name = "raw"

  s3_target {
    path = "s3://example/raw"
  }
}

resource "aws_athena_workgroup" "queries" {
  name = "queries"
}

resource "aws_athena_workgroup" "spark" {
  name = "spark"

  configuration {
    engine_version {
      selected_engine_version = "PySpark engine version 3"
    }
  }
}

resource "aws_athena_capacity_reservation" "kept" {
  name        = "kept"
  target_dpus = 24
}

resource "aws_athena_database" "raw" {
  name   = "raw"
  bucket = "example-results"
}
