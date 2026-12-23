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

locals {
  role = "arn:aws:iam::123456789012:role/run"
}

# The change doubles the size of the jobs, whose environment holds a password.
resource "aws_batch_job_definition" "report" {
  name                  = "report"
  type                  = "container"
  platform_capabilities = ["FARGATE"]
  container_properties = jsonencode({
    image            = "report"
    executionRoleArn = local.role
    environment      = [{ name = "PASSWORD", value = "never-shown" }]
    resourceRequirements = [
      { type = "VCPU", value = "2" },
      { type = "MEMORY", value = "4096" },
    ]
  })
}

# The usage file states the hours of these: On-Demand on Arm, and on Spot.
resource "aws_batch_job_definition" "nightly" {
  name                  = "nightly"
  type                  = "container"
  platform_capabilities = ["FARGATE"]
  container_properties = jsonencode({
    image            = "nightly"
    executionRoleArn = local.role
    ephemeralStorage = { sizeInGiB = 120 }
    runtimePlatform  = { cpuArchitecture = "ARM64", operatingSystemFamily = "LINUX" }
    resourceRequirements = [
      { type = "VCPU", value = "4" },
      { type = "MEMORY", value = "8192" },
    ]
  })
}

# Two containers share a job of half a vCPU.
resource "aws_batch_job_definition" "crawl" {
  name                  = "crawl"
  type                  = "container"
  platform_capabilities = ["FARGATE"]
  ecs_properties = jsonencode({
    taskProperties = [{
      executionRoleArn = local.role
      ephemeralStorage = { sizeInGiB = 30 }
      containers = [
        {
          name  = "crawl"
          image = "crawl"
          resourceRequirements = [
            { type = "VCPU", value = "0.25" },
            { type = "MEMORY", value = "768" },
          ]
        },
        {
          name  = "proxy"
          image = "proxy"
          resourceRequirements = [
            { type = "MEMORY", value = "256" },
            { type = "VCPU", value = "0.25" },
          ]
        },
      ]
    }]
  })
}

# The size of a job that names a new role is known only after the apply.
resource "aws_iam_role" "run" {
  name               = "run"
  assume_role_policy = jsonencode({ Version = "2012-10-17", Statement = [] })
}

resource "aws_batch_job_definition" "new" {
  name                  = "new"
  type                  = "container"
  platform_capabilities = ["FARGATE"]
  container_properties = jsonencode({
    image            = "new"
    executionRoleArn = aws_iam_role.run.arn
    resourceRequirements = [
      { type = "VCPU", value = "1" },
      { type = "MEMORY", value = "2048" },
    ]
  })
}

# These run on instances: one says so and one says nothing.
resource "aws_batch_job_definition" "stated" {
  name                  = "stated"
  type                  = "container"
  platform_capabilities = ["EC2"]
  container_properties  = jsonencode({ image = "stated", resourceRequirements = [{ type = "VCPU", value = "1" }, { type = "MEMORY", value = "2048" }] })
}

resource "aws_batch_job_definition" "unstated" {
  name                 = "unstated"
  type                 = "container"
  container_properties = jsonencode({ image = "unstated", resourceRequirements = [{ type = "VCPU", value = "1" }, { type = "MEMORY", value = "2048" }] })
}
