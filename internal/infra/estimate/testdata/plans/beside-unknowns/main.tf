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

# Values that only an apply gives, and usage that nobody stated.
resource "terraform_data" "later" {
  input = "later"
}

resource "terraform_data" "count" {
  input = 3
}

resource "terraform_data" "names" {
  input = ["orders"]
}

resource "terraform_data" "switch" {
  input = true
}

resource "aws_lambda_function" "app" {
  function_name = "app"
  role          = "arn:aws:iam::123456789012:role/app"
  image_uri     = "123456789012.dkr.ecr.eu-central-1.amazonaws.com/app:1"
  package_type  = "Image"
}

resource "aws_lambda_event_source_mapping" "least" {
  function_name    = aws_lambda_function.app.arn
  event_source_arn = "arn:aws:sqs:eu-central-1:123456789012:orders"

  provisioned_poller_config {
    minimum_pollers = terraform_data.count.output
  }
}

resource "aws_lambda_event_source_mapping" "source" {
  function_name    = aws_lambda_function.app.arn
  event_source_arn = terraform_data.later.output
  topics           = terraform_data.names.output

  provisioned_poller_config {
    minimum_pollers = 4
  }
}

resource "aws_eks_addon" "later" {
  cluster_name = "app"
  addon_name   = terraform_data.later.output
}

resource "aws_eks_capability" "later" {
  cluster_name              = "app"
  capability_name           = "later"
  type                      = terraform_data.later.output
  role_arn                  = "arn:aws:iam::123456789012:role/later"
  delete_propagation_policy = "RETAIN"
}

resource "aws_sesv2_dedicated_ip_pool" "later" {
  pool_name    = "later"
  scaling_mode = terraform_data.later.output
}

resource "aws_sesv2_account_vdm_attributes" "later" {
  vdm_enabled = terraform_data.later.output
}

resource "aws_sesv2_account_vdm_attributes" "unstated" {
  vdm_enabled = "ENABLED"
}

resource "aws_sesv2_multi_region_endpoint" "unstated" {
  endpoint_name = "unstated"

  details {
    routes_details {
      region = "eu-west-1"
    }
  }
}

resource "aws_ses_receipt_rule" "later" {
  name          = "later"
  rule_set_name = "main"
  enabled       = terraform_data.switch.output
}

resource "aws_ses_receipt_rule" "unstated" {
  name          = "unstated"
  rule_set_name = "main"
  enabled       = true
}

resource "aws_ecr_registry_scanning_configuration" "later" {
  scan_type = terraform_data.later.output
}

resource "aws_ecr_registry_scanning_configuration" "unstated" {
  scan_type = "ENHANCED"
}

resource "aws_ecr_replication_configuration" "later" {
  replication_configuration {
    rule {
      destination {
        region      = terraform_data.later.output
        registry_id = "123456789012"
      }
    }
  }
}

resource "aws_ecr_replication_configuration" "unstated" {
  replication_configuration {
    rule {
      destination {
        region      = "us-east-1"
        registry_id = "123456789012"
      }
    }
  }
}

resource "aws_s3_bucket" "data" {
  bucket = "example-data"
}

resource "aws_s3_bucket_inventory" "later" {
  bucket                   = aws_s3_bucket.data.id
  name                     = "later"
  enabled                  = terraform_data.switch.output
  included_object_versions = "All"

  schedule {
    frequency = "Daily"
  }

  destination {
    bucket {
      format     = "ORC"
      bucket_arn = "arn:aws:s3:::example-lists"
    }
  }
}

resource "aws_s3_bucket_metadata_configuration" "later" {
  bucket = aws_s3_bucket.data.id

  metadata_configuration {
    inventory_table_configuration {
      configuration_state = terraform_data.later.output
    }

    journal_table_configuration {
      record_expiration {
        expiration = "DISABLED"
      }
    }
  }
}

resource "aws_s3_bucket_accelerate_configuration" "later" {
  bucket = aws_s3_bucket.data.id
  status = terraform_data.later.output
}

resource "aws_s3_bucket_accelerate_configuration" "unstated" {
  bucket = "example-unstated"
  status = "Enabled"
}

resource "aws_s3_bucket_replication_configuration" "unstated" {
  bucket = aws_s3_bucket.data.id
  role   = "arn:aws:iam::123456789012:role/replication"

  rule {
    id     = "all"
    status = "Enabled"

    destination {
      bucket = "arn:aws:s3:::example-copy"

      metrics {
        status = "Enabled"
      }

      replication_time {
        status = "Enabled"

        time {
          minutes = 15
        }
      }
    }
  }
}

resource "aws_s3_bucket_replication_configuration" "later" {
  bucket = aws_s3_bucket.data.id
  role   = "arn:aws:iam::123456789012:role/replication"

  rule {
    id     = "all"
    status = "Enabled"

    destination {
      bucket = "arn:aws:s3:::example-copy"

      metrics {
        status = terraform_data.later.output
      }

      replication_time {
        status = terraform_data.later.output

        time {
          minutes = 15
        }
      }
    }
  }
}

resource "aws_s3control_storage_lens_configuration" "later" {
  config_id = "later"

  storage_lens_configuration {
    enabled = terraform_data.switch.output

    account_level {
      activity_metrics {
        enabled = true
      }

      bucket_level {}
    }
  }
}

resource "aws_s3control_storage_lens_configuration" "advanced_later" {
  config_id = "advanced-later"

  storage_lens_configuration {
    enabled = true

    account_level {
      activity_metrics {
        enabled = terraform_data.switch.output
      }

      bucket_level {}
    }
  }
}

resource "aws_s3_directory_bucket" "later" {
  bucket = "example--euc1-az1--x-s3"

  location {
    name = "euc1-az1"
    type = terraform_data.later.output
  }
}

resource "aws_s3_directory_bucket" "unstated" {
  bucket = "example2--euc1-az1--x-s3"

  location {
    name = "euc1-az1"
  }
}

resource "aws_s3control_access_grants_instance" "unstated" {
}
