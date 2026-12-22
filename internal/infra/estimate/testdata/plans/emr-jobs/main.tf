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

resource "aws_emrserverless_application" "x86" {
  name          = "x86"
  release_label = "emr-7.10.0"
  type          = "SPARK"

  initial_capacity {
    initial_capacity_type = "Driver"

    initial_capacity_config {
      worker_count = 1

      worker_configuration {
        cpu    = "4 vCPU"
        memory = "16 GB"
      }
    }
  }
}

resource "aws_emrserverless_application" "arm" {
  name          = "arm"
  release_label = "emr-7.10.0"
  type          = "SPARK"
  architecture  = "ARM64"
}

# The usage file states nothing of it.
resource "aws_emrserverless_application" "quiet" {
  name          = "quiet"
  release_label = "emr-7.10.0"
  type          = "HIVE"
}

resource "aws_emrcontainers_virtual_cluster" "nodes" {
  name = "nodes"

  container_provider {
    id   = "jobs"
    type = "EKS"

    info {
      eks_info {
        namespace = "spark"
      }
    }
  }
}

# The usage file states nothing of it.
resource "aws_emrcontainers_virtual_cluster" "quiet" {
  name = "quiet"

  container_provider {
    id   = "jobs"
    type = "EKS"

    info {
      eks_info {
        namespace = "quiet"
      }
    }
  }
}

resource "aws_emrcontainers_virtual_cluster" "fargate" {
  name = "fargate"

  container_provider {
    id   = "jobs"
    type = "EKS"

    info {
      eks_info {
        namespace = "fargate"
      }
    }
  }
}
