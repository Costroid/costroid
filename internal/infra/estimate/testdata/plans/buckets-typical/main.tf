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

resource "aws_s3_bucket" "data" {
  bucket = "example-data"
}

resource "aws_s3_bucket_inventory" "daily" {
  bucket                   = aws_s3_bucket.data.id
  name                     = "daily"
  included_object_versions = "All"

  schedule {
    frequency = "Daily"
  }

  destination {
    bucket {
      format     = "Parquet"
      bucket_arn = "arn:aws:s3:::example-lists"
    }
  }
}

resource "aws_s3_bucket_inventory" "off" {
  bucket                   = aws_s3_bucket.data.id
  name                     = "off"
  enabled                  = false
  included_object_versions = "Current"

  schedule {
    frequency = "Weekly"
  }

  destination {
    bucket {
      format     = "CSV"
      bucket_arn = "arn:aws:s3:::example-lists"
    }
  }
}

resource "aws_s3_bucket_analytics_configuration" "all" {
  bucket = aws_s3_bucket.data.id
  name   = "all"
}

# Sixteen request metrics, unless the usage file states how many it sends.
resource "aws_s3_bucket_metric" "all" {
  bucket = aws_s3_bucket.data.id
  name   = "all"
}

resource "aws_s3_bucket_metric" "some" {
  bucket = aws_s3_bucket.data.id
  name   = "some"

  filter {
    prefix = "images/"
  }
}

resource "aws_s3_bucket_metadata_configuration" "live" {
  bucket = aws_s3_bucket.data.id

  metadata_configuration {
    inventory_table_configuration {
      configuration_state = "ENABLED"
    }

    journal_table_configuration {
      record_expiration {
        days       = 30
        expiration = "ENABLED"
      }
    }
  }
}

resource "aws_s3_bucket_metadata_configuration" "small" {
  bucket = "example-small"

  metadata_configuration {
    inventory_table_configuration {
      configuration_state = "ENABLED"
    }

    journal_table_configuration {
      record_expiration {
        expiration = "DISABLED"
      }
    }
  }
}

resource "aws_s3_bucket_metadata_configuration" "journal" {
  bucket = "example-journal"

  metadata_configuration {
    inventory_table_configuration {
      configuration_state = "DISABLED"
    }

    journal_table_configuration {
      record_expiration {
        expiration = "DISABLED"
      }
    }
  }
}

resource "aws_s3_bucket_intelligent_tiering_configuration" "archive" {
  bucket = aws_s3_bucket.data.id
  name   = "archive"

  tiering {
    access_tier = "ARCHIVE_ACCESS"
    days        = 125
  }
}

resource "aws_s3_bucket_accelerate_configuration" "on" {
  bucket = aws_s3_bucket.data.id
  status = "Enabled"
}

resource "aws_s3_bucket_accelerate_configuration" "off" {
  bucket = "example-slow"
  status = "Suspended"
}

# Copies in the same Region, copies to another one, and copies on time.
resource "aws_s3_bucket_replication_configuration" "near" {
  bucket = aws_s3_bucket.data.id
  role   = "arn:aws:iam::123456789012:role/replication"

  rule {
    id     = "all"
    status = "Enabled"

    destination {
      bucket = "arn:aws:s3:::example-copy"
    }
  }
}

resource "aws_s3_bucket_replication_configuration" "far" {
  bucket = aws_s3_bucket.data.id
  role   = "arn:aws:iam::123456789012:role/replication"

  rule {
    id     = "all"
    status = "Enabled"

    destination {
      bucket = "arn:aws:s3:::example-copy"
    }
  }
}

resource "aws_s3_bucket_replication_configuration" "timed" {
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

resource "aws_s3_bucket_replication_configuration" "near_timed" {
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

# The free tier of Storage Lens, the advanced one, and an advanced one that is off.
resource "aws_s3control_storage_lens_configuration" "free" {
  config_id = "free"

  storage_lens_configuration {
    enabled = true

    account_level {
      bucket_level {}
    }
  }
}

resource "aws_s3control_storage_lens_configuration" "advanced" {
  config_id = "advanced"

  storage_lens_configuration {
    enabled = true

    account_level {
      activity_metrics {
        enabled = true
      }

      bucket_level {}
    }
  }
}

resource "aws_s3control_storage_lens_configuration" "prefixes" {
  config_id = "prefixes"

  storage_lens_configuration {
    enabled = true

    account_level {
      bucket_level {
        prefix_level {
          storage_metrics {
            enabled = true
          }
        }
      }
    }
  }
}

resource "aws_s3control_storage_lens_configuration" "off" {
  config_id = "off"

  storage_lens_configuration {
    enabled = false

    account_level {
      activity_metrics {
        enabled = true
      }

      bucket_level {}
    }
  }
}

# Each setting alone makes a dashboard an advanced one.
resource "aws_s3control_storage_lens_configuration" "alone" {
  for_each = toset([
    "account-activity_metrics",
    "account-advanced_cost_optimization_metrics",
    "account-advanced_data_protection_metrics",
    "account-advanced_performance_metrics",
    "account-detailed_status_code_metrics",
    "bucket-activity_metrics",
    "bucket-advanced_cost_optimization_metrics",
    "bucket-advanced_data_protection_metrics",
    "bucket-advanced_performance_metrics",
    "bucket-detailed_status_code_metrics",
    "cloudwatch",
    "none",
  ])
  config_id = each.key

  storage_lens_configuration {
    enabled = true

    account_level {
      activity_metrics {
        enabled = each.key == "account-activity_metrics"
      }

      advanced_cost_optimization_metrics {
        enabled = each.key == "account-advanced_cost_optimization_metrics"
      }

      advanced_data_protection_metrics {
        enabled = each.key == "account-advanced_data_protection_metrics"
      }

      advanced_performance_metrics {
        enabled = each.key == "account-advanced_performance_metrics"
      }

      detailed_status_code_metrics {
        enabled = each.key == "account-detailed_status_code_metrics"
      }

      bucket_level {
        activity_metrics {
          enabled = each.key == "bucket-activity_metrics"
        }

        advanced_cost_optimization_metrics {
          enabled = each.key == "bucket-advanced_cost_optimization_metrics"
        }

        advanced_data_protection_metrics {
          enabled = each.key == "bucket-advanced_data_protection_metrics"
        }

        advanced_performance_metrics {
          enabled = each.key == "bucket-advanced_performance_metrics"
        }

        detailed_status_code_metrics {
          enabled = each.key == "bucket-detailed_status_code_metrics"
        }
      }
    }

    data_export {
      cloud_watch_metrics {
        enabled = each.key == "cloudwatch"
      }
    }
  }
}

resource "aws_s3_directory_bucket" "fast" {
  bucket = "example--euc1-az1--x-s3"

  location {
    name = "euc1-az1"
  }
}

resource "aws_s3_directory_bucket" "local" {
  bucket = "example--euc1-ham1-az1--x-s3"

  location {
    name = "euc1-ham1-az1"
    type = "LocalZone"
  }

  data_redundancy = "SingleLocalZone"
}

resource "aws_s3control_access_grants_instance" "main" {
}
