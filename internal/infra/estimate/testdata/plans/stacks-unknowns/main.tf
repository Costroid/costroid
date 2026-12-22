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

resource "aws_cloudfront_monitoring_subscription" "later" {
  distribution_id = "E1ABCDEFGHIJKL"

  monitoring_subscription {
    realtime_metrics_subscription_config {
      realtime_metrics_subscription_status = terraform_data.late.output == "x" ? "Enabled" : "Disabled"
    }
  }
}
