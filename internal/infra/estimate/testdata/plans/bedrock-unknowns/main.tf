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

resource "aws_bedrock_provisioned_model_throughput" "term" {
  model_arn = "arn:aws:bedrock:eu-central-1::foundation-model/amazon.titan-embed-text-v1:2:8k"
  model_units = 1
  provisioned_model_name = "term"
  commitment_duration = terraform_data.late.output == "x" ? "OneMonth" : "SixMonths"
}

resource "aws_bedrock_provisioned_model_throughput" "units" {
  model_arn = "arn:aws:bedrock:eu-central-1::foundation-model/amazon.titan-embed-text-v1:2:8k"
  model_units = terraform_data.late.output == "x" ? 1 : 2
  provisioned_model_name = "units"
}

resource "aws_bedrock_provisioned_model_throughput" "model" {
  model_arn = terraform_data.late.output == "x" ? "arn:aws:bedrock:eu-central-1::foundation-model/amazon.titan-embed-text-v1:2:8k" : "arn:aws:bedrock:eu-central-1::foundation-model/cohere.embed-english-v3:0:512"
  model_units = 1
  provisioned_model_name = "model"
}

resource "aws_bedrock_custom_model" "base" {
  region = "us-east-1"
  base_model_identifier = terraform_data.late.output == "x" ? "arn:aws:bedrock:us-east-1::foundation-model/amazon.nova-pro-v1:0:300k" : "arn:aws:bedrock:us-east-1::foundation-model/amazon.nova-2-lite-v1:0:256k"
  custom_model_name = "base"
  job_name = "base"
  role_arn = "arn:aws:iam::123456789012:role/bedrock"
  hyperparameters = {
    epochCount = "1"
  }

  output_data_config {
    s3_uri = "s3://models/base/"
  }

  training_data_config {
    s3_uri = "s3://data/base.jsonl"
  }
}

resource "aws_bedrock_provisioned_model_throughput" "base" {
  region = "us-east-1"
  model_arn = aws_bedrock_custom_model.base.custom_model_arn
  model_units = 1
  provisioned_model_name = "base"
}
