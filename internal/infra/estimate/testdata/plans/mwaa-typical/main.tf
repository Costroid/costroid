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

# A small environment, with one worker, two schedulers and two web servers.
resource "aws_mwaa_environment" "default" {
  name               = "default"
  dag_s3_path        = "dags/"
  execution_role_arn = "arn:aws:iam::123456789012:role/airflow"
  source_bucket_arn  = "arn:aws:s3:::dags"

  network_configuration {
    security_group_ids = ["sg-0123456789abcdef0"]
    subnet_ids         = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }
}

# Two workers, one scheduler and one web server more than an environment comes with.
resource "aws_mwaa_environment" "steady" {
  name               = "steady"
  dag_s3_path        = "dags/"
  execution_role_arn = "arn:aws:iam::123456789012:role/airflow"
  source_bucket_arn  = "arn:aws:s3:::dags"
  environment_class  = "mw1.medium"
  min_workers        = 3
  max_workers        = 3
  schedulers         = 3
  min_webservers     = 3
  max_webservers     = 3

  logging_configuration {
    task_logs {
      enabled   = true
      log_level = "INFO"
    }
  }

  network_configuration {
    security_group_ids = ["sg-0123456789abcdef0"]
    subnet_ids         = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }
}

# The usage file states the hours of what is added under load.
resource "aws_mwaa_environment" "scaling" {
  name               = "scaling"
  dag_s3_path        = "dags/"
  execution_role_arn = "arn:aws:iam::123456789012:role/airflow"
  source_bucket_arn  = "arn:aws:s3:::dags"
  environment_class  = "mw1.small"
  min_workers        = 2
  max_workers        = 20
  max_webservers     = 4

  network_configuration {
    security_group_ids = ["sg-0123456789abcdef0"]
    subnet_ids         = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }
}

# A micro environment adds nothing.
resource "aws_mwaa_environment" "micro" {
  name               = "micro"
  dag_s3_path        = "dags/"
  execution_role_arn = "arn:aws:iam::123456789012:role/airflow"
  source_bucket_arn  = "arn:aws:s3:::dags"
  environment_class  = "mw1.micro"
  min_workers        = 1
  max_workers        = 1
  schedulers         = 1
  min_webservers     = 1
  max_webservers     = 1

  network_configuration {
    security_group_ids = ["sg-0123456789abcdef0"]
    subnet_ids         = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }
}

# The largest class.
resource "aws_mwaa_environment" "huge" {
  name               = "huge"
  dag_s3_path        = "dags/"
  execution_role_arn = "arn:aws:iam::123456789012:role/airflow"
  source_bucket_arn  = "arn:aws:s3:::dags"
  environment_class  = "mw1.2xlarge"
  min_workers        = 1
  max_workers        = 1
  schedulers         = 2

  network_configuration {
    security_group_ids = ["sg-0123456789abcdef0"]
    subnet_ids         = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }
}

resource "terraform_data" "word" {}

# A class known at apply.
resource "aws_mwaa_environment" "later" {
  name               = "later"
  dag_s3_path        = "dags/"
  execution_role_arn = "arn:aws:iam::123456789012:role/airflow"
  source_bucket_arn  = "arn:aws:s3:::dags"
  environment_class  = terraform_data.word.id

  network_configuration {
    security_group_ids = ["sg-0123456789abcdef0"]
    subnet_ids         = ["subnet-0123456789abcdef0", "subnet-0fedcba9876543210"]
  }
}
