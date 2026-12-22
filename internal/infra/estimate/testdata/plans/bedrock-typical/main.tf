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

resource "aws_bedrock_provisioned_model_throughput" "embeddings" {
  model_arn = "arn:aws:bedrock:eu-central-1::foundation-model/amazon.titan-embed-text-v1:2:8k"
  model_units = 2
  provisioned_model_name = "embeddings"
  commitment_duration = "OneMonth"
}

# Without a commitment the hour costs more.
resource "aws_bedrock_provisioned_model_throughput" "embeddings_free" {
  model_arn = "arn:aws:bedrock:eu-central-1::foundation-model/amazon.titan-embed-text-v1:2:8k"
  model_units = 1
  provisioned_model_name = "embeddings-free"
}

resource "aws_bedrock_provisioned_model_throughput" "cohere" {
  model_arn = "arn:aws:bedrock:eu-central-1::foundation-model/cohere.embed-english-v3:0:512"
  model_units = 1
  provisioned_model_name = "cohere"
  commitment_duration = "SixMonths"
}

resource "aws_bedrock_provisioned_model_throughput" "cohere_month" {
  model_arn = "arn:aws:bedrock:eu-central-1::foundation-model/cohere.embed-english-v3:0:512"
  model_units = 3
  provisioned_model_name = "cohere-month"
  commitment_duration = "OneMonth"
}

# The price list has no price for Anthropic's models.
resource "aws_bedrock_provisioned_model_throughput" "claude" {
  model_arn = "arn:aws:bedrock:eu-central-1::foundation-model/anthropic.claude-3-haiku-20240307-v1:0:48k"
  model_units = 1
  provisioned_model_name = "claude"
  commitment_duration = "OneMonth"
}

# The model is not sold this way in Frankfurt.
resource "aws_bedrock_provisioned_model_throughput" "nova_unsold" {
  model_arn = "arn:aws:bedrock:eu-central-1::foundation-model/amazon.nova-pro-v1:0:24k"
  model_units = 1
  provisioned_model_name = "nova-unsold"
  commitment_duration = "OneMonth"
}

resource "aws_bedrock_provisioned_model_throughput" "nova" {
  region = "us-east-1"
  model_arn = "arn:aws:bedrock:us-east-1::foundation-model/amazon.nova-pro-v1:0:24k"
  model_units = 1
  provisioned_model_name = "nova"
  commitment_duration = "SixMonths"
}

resource "aws_bedrock_provisioned_model_throughput" "cohere_us" {
  region = "us-east-1"
  model_arn = "arn:aws:bedrock:us-east-1::foundation-model/cohere.embed-multilingual-v3:0:512"
  model_units = 2
  provisioned_model_name = "cohere-us"
}

# AWS sells the base image model only with a commitment.
resource "aws_bedrock_provisioned_model_throughput" "images" {
  region = "us-east-1"
  model_arn = "arn:aws:bedrock:us-east-1::foundation-model/amazon.titan-image-generator-v2:0"
  model_units = 1
  provisioned_model_name = "images"
}

resource "aws_bedrock_provisioned_model_throughput" "images_month" {
  region = "us-east-1"
  model_arn = "arn:aws:bedrock:us-east-1::foundation-model/amazon.titan-image-generator-v2:0"
  model_units = 1
  provisioned_model_name = "images-month"
  commitment_duration = "OneMonth"
}

resource "aws_bedrock_custom_model" "support" {
  region = "us-east-1"
  base_model_identifier = "arn:aws:bedrock:us-east-1::foundation-model/amazon.nova-pro-v1:0:300k"
  custom_model_name = "support"
  job_name = "support"
  role_arn = "arn:aws:iam::123456789012:role/bedrock"
  hyperparameters = {
    epochCount = "1"
  }

  output_data_config {
    s3_uri = "s3://models/support/"
  }

  training_data_config {
    s3_uri = "s3://data/support.jsonl"
  }
}

resource "aws_bedrock_custom_model" "pictures" {
  region = "us-east-1"
  base_model_identifier = "arn:aws:bedrock:us-east-1::foundation-model/amazon.titan-image-generator-v2:0"
  custom_model_name = "pictures"
  job_name = "pictures"
  role_arn = "arn:aws:iam::123456789012:role/bedrock"
  hyperparameters = {
    epochCount = "1"
  }

  output_data_config {
    s3_uri = "s3://models/pictures/"
  }

  training_data_config {
    s3_uri = "s3://data/pictures.jsonl"
  }
}

resource "aws_bedrock_custom_model" "haiku" {
  region = "us-east-1"
  base_model_identifier = "arn:aws:bedrock:us-east-1::foundation-model/anthropic.claude-3-haiku-20240307-v1:0:200k"
  custom_model_name = "haiku"
  job_name = "haiku"
  role_arn = "arn:aws:iam::123456789012:role/bedrock"
  hyperparameters = {
    epochCount = "1"
  }

  output_data_config {
    s3_uri = "s3://models/haiku/"
  }

  training_data_config {
    s3_uri = "s3://data/haiku.jsonl"
  }
}

# A customized model costs what its base model does.
resource "aws_bedrock_provisioned_model_throughput" "support" {
  region = "us-east-1"
  model_arn = aws_bedrock_custom_model.support.custom_model_arn
  model_units = 1
  provisioned_model_name = "support"
}

# Once customized, the image model is sold without a commitment, at its own price.
resource "aws_bedrock_provisioned_model_throughput" "pictures" {
  region = "us-east-1"
  model_arn = aws_bedrock_custom_model.pictures.custom_model_arn
  model_units = 1
  provisioned_model_name = "pictures"
}

# Its ARN names the base model, though the plan does not make it.
resource "aws_bedrock_provisioned_model_throughput" "trained" {
  region = "us-east-1"
  model_arn = "arn:aws:bedrock:us-east-1:123456789012:custom-model/amazon.titan-image-generator-v2:0/a1b2c3d4e5f6"
  model_units = 1
  provisioned_model_name = "trained"
  commitment_duration = "SixMonths"
}
