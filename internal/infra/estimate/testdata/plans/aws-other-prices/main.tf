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

# Shield Advanced protects the shop's balancer and not the blog's.
resource "aws_shield_subscription" "organization" {}

resource "aws_shield_protection" "shop" {
  name         = "shop"
  resource_arn = aws_lb.shop.arn
}

resource "aws_wafv2_web_acl" "shop" {
  name  = "shop"
  scope = "REGIONAL"

  default_action {
    allow {}
  }

  rule {
    name     = "AWSManagedRulesCommonRuleSet"
    priority = 1

    override_action {
      none {}
    }

    statement {
      managed_rule_group_statement {
        name        = "AWSManagedRulesCommonRuleSet"
        vendor_name = "AWS"
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "AWSManagedRulesCommonRuleSet"
      sampled_requests_enabled   = false
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "shop"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl_association" "shop" {
  web_acl_arn  = aws_wafv2_web_acl.shop.arn
  resource_arn = aws_lb.shop.arn
}

resource "aws_lb" "shop" {
  subnets = ["subnet-0123456789abcdef0", "subnet-0123456789abcdef1"]
}

resource "aws_wafv2_web_acl" "blog" {
  name  = "blog"
  scope = "REGIONAL"

  default_action {
    allow {}
  }

  rule {
    name     = "AWSManagedRulesCommonRuleSet"
    priority = 1

    override_action {
      none {}
    }

    statement {
      managed_rule_group_statement {
        name        = "AWSManagedRulesCommonRuleSet"
        vendor_name = "AWS"
      }
    }

    visibility_config {
      cloudwatch_metrics_enabled = false
      metric_name                = "AWSManagedRulesCommonRuleSet"
      sampled_requests_enabled   = false
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = false
    metric_name                = "blog"
    sampled_requests_enabled   = false
  }
}

resource "aws_wafv2_web_acl_association" "blog" {
  web_acl_arn  = aws_wafv2_web_acl.blog.arn
  resource_arn = aws_lb.blog.arn
}

resource "aws_lb" "blog" {
  subnets = ["subnet-0123456789abcdef0", "subnet-0123456789abcdef1"]
}

resource "aws_fms_policy" "web" {
  name                  = "web"
  exclude_resource_tags = false
  remediation_enabled   = false
  resource_type         = "AWS::ElasticLoadBalancingV2::LoadBalancer"

  security_service_policy_data {
    type                 = "WAFV2"
    managed_service_data = "{}"
  }
}

# What runs in this VPC and states no tenancy is a Dedicated Instance.
resource "aws_vpc" "alone" {
  cidr_block       = "10.0.0.0/16"
  instance_tenancy = "dedicated"
}

resource "aws_subnet" "alone" {
  vpc_id            = aws_vpc.alone.id
  cidr_block        = "10.0.1.0/24"
  availability_zone = "eu-central-1a"
}

resource "aws_instance" "alone" {
  ami           = "ami-0123456789abcdef0"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.alone.id
}

resource "aws_spot_instance_request" "alone" {
  ami           = "ami-0123456789abcdef0"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.alone.id
}

resource "aws_spot_fleet_request" "alone" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 2

  launch_specification {
    ami           = "ami-0123456789abcdef0"
    instance_type = "m7i.large"
    subnet_id     = aws_subnet.alone.id
  }
}

# These state it, in a VPC of the usual kind.
resource "aws_spot_fleet_request" "stated" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 3

  launch_specification {
    ami               = "ami-0123456789abcdef0"
    instance_type     = "m7i.large"
    placement_tenancy = "dedicated"
  }
}

resource "aws_launch_template" "dedicated" {
  image_id      = "ami-0123456789abcdef0"
  instance_type = "m7i.large"

  placement {
    tenancy = "dedicated"
  }
}

resource "aws_ec2_fleet" "dedicated" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.dedicated.id
      version            = "1"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 2
  }
}

resource "aws_imagebuilder_infrastructure_configuration" "dedicated" {
  name                  = "dedicated"
  instance_profile_name = "build"
  instance_types        = ["m7i.large"]

  placement {
    tenancy = "dedicated"
  }
}

resource "aws_imagebuilder_image_pipeline" "app" {
  name                             = "app"
  image_recipe_arn                 = "arn:aws:imagebuilder:eu-central-1:123456789012:image-recipe/app/1.0.0"
  infrastructure_configuration_arn = aws_imagebuilder_infrastructure_configuration.dedicated.arn
}

# The subnet alone says that the instances run in the Local Zone of Istanbul.
resource "aws_vpc" "main" {
  cidr_block = "10.1.0.0/16"
}

resource "aws_subnet" "istanbul" {
  vpc_id            = aws_vpc.main.id
  cidr_block        = "10.1.1.0/24"
  availability_zone = "eu-central-1-ist-1a"
}

resource "aws_instance" "istanbul" {
  ami           = "ami-0123456789abcdef0"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.istanbul.id
}

resource "aws_spot_instance_request" "istanbul" {
  ami           = "ami-0123456789abcdef0"
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.istanbul.id
}

# The index and the replica of one table are resources of their own.
resource "aws_dynamodb_table" "orders" {
  name             = "orders"
  hash_key         = "id"
  read_capacity    = 10
  write_capacity   = 5
  stream_enabled   = true
  stream_view_type = "NEW_AND_OLD_IMAGES"

  attribute {
    name = "id"
    type = "S"
  }

  lifecycle {
    ignore_changes = [replica]
  }
}

resource "aws_dynamodb_global_secondary_index" "orders_by_day" {
  table_name = aws_dynamodb_table.orders.name
  index_name = "orders_by_day"

  projection {
    projection_type = "ALL"
  }

  provisioned_throughput {
    read_capacity_units  = 12
    write_capacity_units = 6
  }

  key_schema {
    attribute_name = "day"
    attribute_type = "S"
    key_type       = "HASH"
  }
}

resource "aws_dynamodb_table_replica" "orders" {
  global_table_arn = aws_dynamodb_table.orders.arn
  region           = "us-east-1"
}

# AWS makes the Kinesis stream of an activity stream itself.
resource "aws_rds_cluster" "ledger" {
  cluster_identifier  = "ledger"
  engine              = "aurora-postgresql"
  engine_version      = "16.6"
  master_username     = "app"
  master_password     = "invented-password"
  skip_final_snapshot = true
}

resource "aws_rds_cluster_activity_stream" "ledger" {
  resource_arn = aws_rds_cluster.ledger.arn
  mode         = "async"
  kms_key_id   = "arn:aws:kms:eu-central-1:123456789012:key/00000000-0000-0000-0000-000000000000"
}

resource "aws_vpc_encryption_control" "main" {
  vpc_id = aws_vpc.main.id
  mode   = "monitor"
}

resource "aws_vpc_route_server" "main" {
  amazon_side_asn = 65500
}

resource "aws_vpc_route_server_endpoint" "a" {
  route_server_id = aws_vpc_route_server.main.route_server_id
  subnet_id       = aws_subnet.alone.id
}

resource "aws_vpc_route_server_endpoint" "b" {
  route_server_id = aws_vpc_route_server.main.route_server_id
  subnet_id       = aws_subnet.alone.id
}

resource "aws_route53_zone" "site" {
  name = "example.com"
}

resource "aws_route53_traffic_policy" "site" {
  name     = "site"
  document = "{}"
}

resource "aws_route53_traffic_policy_instance" "site" {
  name                   = "www.example.com"
  traffic_policy_id      = aws_route53_traffic_policy.site.id
  traffic_policy_version = 1
  hosted_zone_id         = aws_route53_zone.site.zone_id
  ttl                    = 60
}

# One fee covers the first hundred associations. The last is of a profile that
# another account shares.
resource "aws_route53profiles_profile" "names" {
  name = "names"
}

resource "aws_route53profiles_association" "alone" {
  name        = "alone"
  profile_id  = aws_route53profiles_profile.names.id
  resource_id = aws_vpc.alone.id
}

resource "aws_route53profiles_association" "main" {
  name        = "main"
  profile_id  = aws_route53profiles_profile.names.id
  resource_id = aws_vpc.main.id
}

resource "aws_route53profiles_association" "shared" {
  name        = "shared"
  profile_id  = "rp-0123456789abcdef"
  resource_id = aws_vpc.main.id
}
