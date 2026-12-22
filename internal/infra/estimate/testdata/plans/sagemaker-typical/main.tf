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

# Every hour of the month, and the 5 GB AWS gives a volume of no stated size.
resource "aws_sagemaker_notebook_instance" "always" {
  name          = "always"
  role_arn      = "arn:aws:iam::123456789012:role/sagemaker"
  instance_type = "ml.t3.medium"
}

# The usage file states the hours it runs.
resource "aws_sagemaker_notebook_instance" "office" {
  name          = "office"
  role_arn      = "arn:aws:iam::123456789012:role/sagemaker"
  instance_type = "ml.m5.xlarge"
  volume_size   = 50
}

resource "aws_sagemaker_model" "ranker" {
  name               = "ranker"
  execution_role_arn = "arn:aws:iam::123456789012:role/sagemaker"

  primary_container {
    image = "123456789012.dkr.ecr.eu-central-1.amazonaws.com/ranker:1"
  }
}

# Two variants of a known volume.
resource "aws_sagemaker_endpoint_configuration" "ranker" {
  name = "ranker"

  production_variants {
    variant_name           = "current"
    model_name             = aws_sagemaker_model.ranker.name
    initial_instance_count = 2
    instance_type          = "ml.c5.xlarge"
    volume_size_in_gb      = 30
  }

  production_variants {
    variant_name           = "next"
    model_name             = aws_sagemaker_model.ranker.name
    initial_instance_count = 1
    instance_type          = "ml.g5.xlarge"
    volume_size_in_gb      = 100
  }
}

resource "aws_sagemaker_endpoint" "ranker" {
  name                 = "ranker"
  endpoint_config_name = aws_sagemaker_endpoint_configuration.ranker.name
}

# A shadow variant takes a copy of the requests on instances and volumes of its own.
resource "aws_sagemaker_endpoint_configuration" "tested" {
  name = "tested"

  production_variants {
    variant_name           = "current"
    model_name             = aws_sagemaker_model.ranker.name
    initial_instance_count = 1
    instance_type          = "ml.c5.xlarge"
    volume_size_in_gb      = 30
  }

  shadow_production_variants {
    variant_name           = "shadow"
    model_name             = aws_sagemaker_model.ranker.name
    initial_instance_count = 2
    instance_type          = "ml.m5.xlarge"
    volume_size_in_gb      = 20
  }
}

resource "aws_sagemaker_endpoint" "tested" {
  name                 = "tested"
  endpoint_config_name = aws_sagemaker_endpoint_configuration.tested.name
}

# A shadow variant that states no volume.
resource "aws_sagemaker_endpoint_configuration" "unsized" {
  name = "unsized"

  production_variants {
    variant_name           = "current"
    model_name             = aws_sagemaker_model.ranker.name
    initial_instance_count = 1
    instance_type          = "ml.c5.xlarge"
    volume_size_in_gb      = 30
  }

  shadow_production_variants {
    variant_name           = "shadow"
    model_name             = aws_sagemaker_model.ranker.name
    initial_instance_count = 2
    instance_type          = "ml.m5.xlarge"
  }
}

resource "aws_sagemaker_endpoint" "unsized" {
  name                 = "unsized"
  endpoint_config_name = aws_sagemaker_endpoint_configuration.unsized.name
}

# It scales, and the usage file states how many instances run.
resource "aws_sagemaker_endpoint_configuration" "batch" {
  name = "batch"

  production_variants {
    variant_name           = "only"
    model_name             = aws_sagemaker_model.ranker.name
    initial_instance_count = 1
    instance_type          = "ml.c5.xlarge"
  }

  async_inference_config {
    output_config {
      s3_output_path = "s3://answers/"
    }
  }
}

resource "aws_sagemaker_endpoint" "batch" {
  name                 = "batch"
  endpoint_config_name = aws_sagemaker_endpoint_configuration.batch.name
}

resource "aws_sagemaker_endpoint_configuration" "seldom" {
  name = "seldom"

  production_variants {
    variant_name = "on-demand"
    model_name   = aws_sagemaker_model.ranker.name

    serverless_config {
      max_concurrency   = 5
      memory_size_in_mb = 2048
    }
  }

  production_variants {
    variant_name = "warm"
    model_name   = aws_sagemaker_model.ranker.name

    serverless_config {
      max_concurrency         = 5
      memory_size_in_mb       = 4096
      provisioned_concurrency = 2
    }
  }
}

resource "aws_sagemaker_endpoint" "seldom" {
  name                 = "seldom"
  endpoint_config_name = aws_sagemaker_endpoint_configuration.seldom.name
}

# Small when the plan does not say.
resource "aws_sagemaker_mlflow_tracking_server" "small" {
  tracking_server_name = "small"
  role_arn             = "arn:aws:iam::123456789012:role/sagemaker"
  artifact_store_uri   = "s3://runs/"
}

resource "aws_sagemaker_mlflow_tracking_server" "large" {
  tracking_server_name = "large"
  tracking_server_size = "Large"
  role_arn             = "arn:aws:iam::123456789012:role/sagemaker"
  artifact_store_uri   = "s3://runs/"
}

resource "aws_sagemaker_feature_group" "clicks" {
  feature_group_name             = "clicks"
  record_identifier_feature_name = "id"
  event_time_feature_name        = "at"
  role_arn                       = "arn:aws:iam::123456789012:role/sagemaker"

  feature_definition {
    feature_name = "id"
    feature_type = "String"
  }

  feature_definition {
    feature_name = "at"
    feature_type = "String"
  }

  online_store_config {
    enable_online_store = true
  }

  offline_store_config {
    s3_storage_config {
      s3_uri = "s3://features/"
    }
  }
}

# It has no online store.
resource "aws_sagemaker_feature_group" "archive" {
  feature_group_name             = "archive"
  record_identifier_feature_name = "id"
  event_time_feature_name        = "at"
  role_arn                       = "arn:aws:iam::123456789012:role/sagemaker"

  feature_definition {
    feature_name = "id"
    feature_type = "String"
  }

  feature_definition {
    feature_name = "at"
    feature_type = "String"
  }

  offline_store_config {
    s3_storage_config {
      s3_uri = "s3://features/"
    }
  }
}

resource "aws_sagemaker_feature_group" "fast" {
  feature_group_name             = "fast"
  record_identifier_feature_name = "id"
  event_time_feature_name        = "at"
  role_arn                       = "arn:aws:iam::123456789012:role/sagemaker"

  feature_definition {
    feature_name = "id"
    feature_type = "String"
  }

  feature_definition {
    feature_name = "at"
    feature_type = "String"
  }

  online_store_config {
    enable_online_store = true
    storage_type        = "InMemory"
  }
}

resource "aws_sagemaker_feature_group" "steady" {
  feature_group_name             = "steady"
  record_identifier_feature_name = "id"
  event_time_feature_name        = "at"
  role_arn                       = "arn:aws:iam::123456789012:role/sagemaker"

  feature_definition {
    feature_name = "id"
    feature_type = "String"
  }

  feature_definition {
    feature_name = "at"
    feature_type = "String"
  }

  online_store_config {
    enable_online_store = true
  }

  throughput_config {
    throughput_mode                  = "Provisioned"
    provisioned_read_capacity_units  = 20
    provisioned_write_capacity_units = 10
  }
}
