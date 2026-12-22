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

  definition = terraform_data.definition.output
}

resource "aws_sfn_alias" "live" {
  name = "live"

  routing_configuration {
    state_machine_version_arn = "arn:aws:states:eu-central-1:123456789012:stateMachine:orders:1"
    weight                    = 100
  }
}

resource "aws_sfn_activity" "review" {
  name = "review"
}
