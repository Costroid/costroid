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

resource "terraform_data" "choice" {
  input = "later"
}

resource "aws_sfn_state_machine" "kind" {
  name       = "kind"
  role_arn   = "arn:aws:iam::123456789012:role/workflow"
  type       = terraform_data.choice.output == "later" ? "EXPRESS" : "STANDARD"

  definition = terraform_data.definition.output
}

resource "aws_sfn_state_machine" "traces" {
  name       = "traces"
  role_arn   = "arn:aws:iam::123456789012:role/workflow"

  tracing_configuration {
    enabled = terraform_data.choice.output == "later"
  }

  definition = terraform_data.definition.output
}
