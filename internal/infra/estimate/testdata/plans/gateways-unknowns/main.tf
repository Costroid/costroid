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

resource "terraform_data" "choice" {
  input = "later"
}

resource "aws_apigatewayv2_api" "kind" {
  name          = "kind"
  protocol_type = terraform_data.choice.output == "later" ? "HTTP" : "WEBSOCKET"
}

resource "aws_api_gateway_rest_api" "place" {
  name = "place"

  endpoint_configuration {
    types = ["REGIONAL"]
  }
}

resource "aws_api_gateway_stage" "size" {
  rest_api_id   = aws_api_gateway_rest_api.place.id
  deployment_id = "dep123"
  stage_name    = "size"

  cache_cluster_enabled = true
  cache_cluster_size    = terraform_data.choice.output == "later" ? "0.5" : "1.6"
}

resource "aws_api_gateway_stage" "perhaps" {
  rest_api_id   = aws_api_gateway_rest_api.place.id
  deployment_id = "dep123"
  stage_name    = "perhaps"

  cache_cluster_enabled = terraform_data.choice.output == "later"
  cache_cluster_size    = "0.5"
}

resource "aws_api_gateway_stage" "unsized" {
  rest_api_id   = aws_api_gateway_rest_api.place.id
  deployment_id = "dep123"
  stage_name    = "unsized"

  cache_cluster_enabled = true
}
