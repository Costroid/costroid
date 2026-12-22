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

# The provider asks AWS to check a definition that the plan knows, so this one is
# known only after apply.
resource "terraform_data" "definition" {
  input = jsonencode({
    StartAt = "Done"
    States  = { Done = { Type = "Succeed" } }
  })
}

resource "aws_sfn_state_machine" "orders" {
  name       = "orders"
  role_arn   = "arn:aws:iam::123456789012:role/workflow"
  type       = "STANDARD"

  definition = terraform_data.definition.output
}

resource "aws_sfn_state_machine" "traced" {
  name       = "traced"
  role_arn   = "arn:aws:iam::123456789012:role/workflow"

  tracing_configuration {
    enabled = true
  }

  definition = terraform_data.definition.output
}

resource "aws_sfn_state_machine" "events" {
  name       = "events"
  role_arn   = "arn:aws:iam::123456789012:role/workflow"
  type       = "EXPRESS"

  definition = terraform_data.definition.output
}

resource "aws_sfn_state_machine" "odd" {
  name       = "odd"
  role_arn   = "arn:aws:iam::123456789012:role/workflow"
  type       = "EXPRESS"

  definition = terraform_data.definition.output
}

resource "aws_sfn_state_machine" "busy" {
  name       = "busy"
  role_arn   = "arn:aws:iam::123456789012:role/workflow"
  type       = "EXPRESS"

  tracing_configuration {
    enabled = true
  }

  definition = terraform_data.definition.output
}

resource "aws_sfn_state_machine" "quiet" {
  name       = "quiet"
  role_arn   = "arn:aws:iam::123456789012:role/workflow"
  type       = "EXPRESS"

  tracing_configuration {
    enabled = false
  }

  definition = terraform_data.definition.output
}
