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

# The images are invented.
data "aws_ami" "all" {
  for_each    = toset(["linux", "windows", "database"])
  most_recent = true
  owners      = ["self"]

  filter {
    name   = "name"
    values = [each.key]
  }
}

# 8 GB of gp3 from the image, and a volume of the template's own with 1,000
# IOPS and 125 MB/s past what gp3 includes.
resource "aws_launch_template" "web" {
  name          = "web"
  image_id      = data.aws_ami.all["linux"].id
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/sdf"
    ebs {
      volume_size = 100
      volume_type = "gp3"
      iops        = 4000
      throughput  = 250
    }
  }
}

# Two On-Demand instances and three on Spot.
resource "aws_ec2_fleet" "web" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.web.id
      version            = aws_launch_template.web.latest_version
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "spot"
    total_target_capacity        = 5
    on_demand_target_capacity    = 2
  }
}

# The template maps the image's root device, so the image's size is not taken.
resource "aws_launch_template" "database" {
  name          = "database"
  image_id      = data.aws_ami.all["database"].id
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 60
      volume_type = "gp2"
    }
  }
}

resource "aws_ec2_fleet" "database" {
  launch_template_config {
    launch_template_specification {
      launch_template_name = aws_launch_template.database.name
      version              = aws_launch_template.database.latest_version
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 2
  }
}

# AWS chooses how many instances it makes from each template.
resource "aws_ec2_fleet" "two_templates" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.web.id
      version            = aws_launch_template.web.latest_version
    }
  }

  launch_template_config {
    launch_template_specification {
      launch_template_id = aws_launch_template.database.id
      version            = aws_launch_template.database.latest_version
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 2
  }
}

# The plan does not hold the template.
resource "aws_ec2_fleet" "elsewhere" {
  launch_template_config {
    launch_template_specification {
      launch_template_id = "lt-00000000000000000"
      version            = "3"
    }

    override {
      instance_type = "m7i.large"
    }
  }

  target_capacity_specification {
    default_target_capacity_type = "on-demand"
    total_target_capacity        = 1
  }
}

resource "aws_spot_fleet_request" "stated" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 2

  launch_specification {
    ami           = data.aws_ami.all["linux"].id
    instance_type = "m7i.large"

    root_block_device {
      volume_size = 50
      volume_type = "gp3"
    }

    ebs_block_device {
      device_name = "/dev/sdf"
      volume_size = 200
      volume_type = "io2"
      iops        = 40000
    }
  }
}

# The root volume and the hours of Windows are the image's.
resource "aws_spot_fleet_request" "windows" {
  iam_fleet_role            = "arn:aws:iam::123456789012:role/fleet"
  target_capacity           = 1
  on_demand_target_capacity = 1

  launch_specification {
    ami           = data.aws_ami.all["windows"].id
    instance_type = "m7i.large"
  }
}

# AWS chooses how many of each it makes, and only one has a second volume.
resource "aws_spot_fleet_request" "differ" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 2

  launch_specification {
    ami           = data.aws_ami.all["linux"].id
    instance_type = "m7i.large"
    subnet_id     = "subnet-0123456789abcdef0"
  }

  launch_specification {
    ami           = data.aws_ami.all["linux"].id
    instance_type = "m7i.large"
    subnet_id     = "subnet-0123456789abcdef1"

    ebs_block_device {
      device_name = "/dev/sdf"
      volume_size = 200
      volume_type = "gp3"
    }
  }
}

# Two specifications that are alike but for the subnet.
resource "aws_spot_fleet_request" "alike" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 2

  launch_specification {
    ami           = data.aws_ami.all["linux"].id
    instance_type = "m7i.large"
    subnet_id     = "subnet-0123456789abcdef0"
  }

  launch_specification {
    ami           = data.aws_ami.all["linux"].id
    instance_type = "m7i.large"
    subnet_id     = "subnet-0123456789abcdef1"
  }
}

resource "aws_spot_fleet_request" "template" {
  iam_fleet_role  = "arn:aws:iam::123456789012:role/fleet"
  target_capacity = 3

  launch_template_config {
    launch_template_specification {
      id      = aws_launch_template.web.id
      version = aws_launch_template.web.latest_version
    }
  }
}

# The usage file states 1,488 hours, which are two months of one instance, so
# the volumes are there twice.
resource "aws_batch_compute_environment" "template" {
  name = "template"
  type = "MANAGED"

  compute_resources {
    type               = "EC2"
    max_vcpus          = 64
    min_vcpus          = 0
    instance_type      = ["m7i.large"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]

    launch_template {
      launch_template_id = aws_launch_template.web.id
      version            = aws_launch_template.web.latest_version
    }
  }
}

# 93 hours, an eighth of the month, of an image with SQL Server.
resource "aws_batch_compute_environment" "override" {
  name = "override"
  type = "MANAGED"

  compute_resources {
    type               = "SPOT"
    max_vcpus          = 64
    min_vcpus          = 0
    instance_type      = ["m7i.large"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]

    ec2_configuration {
      image_id_override = data.aws_ami.all["database"].id
      image_type        = "ECS_AL2023"
    }
  }
}

# The environment and its template name an image each.
resource "aws_batch_compute_environment" "two_images" {
  name = "two-images"
  type = "MANAGED"

  compute_resources {
    type               = "EC2"
    max_vcpus          = 64
    min_vcpus          = 0
    instance_type      = ["m7i.large"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]

    ec2_configuration {
      image_id_override = data.aws_ami.all["windows"].id
      image_type        = "ECS_AL2023"
    }

    launch_template {
      launch_template_name = aws_launch_template.web.name
      version              = aws_launch_template.web.latest_version
    }
  }
}

# Neither names an image, so the usage file states the root volume.
resource "aws_batch_compute_environment" "keyed" {
  name = "keyed"
  type = "MANAGED"

  compute_resources {
    type               = "EC2"
    max_vcpus          = 64
    min_vcpus          = 0
    instance_type      = ["m7i.large"]
    instance_role      = "arn:aws:iam::123456789012:instance-profile/batch"
    security_group_ids = ["sg-0123456789abcdef0"]
    subnets            = ["subnet-0123456789abcdef0"]
  }
}

resource "aws_lambda_capacity_provider" "keyed" {
  name = "keyed"

  instance_requirements = [{
    allowed_instance_types  = ["m7i.large"]
    architectures           = ["x86_64"]
    excluded_instance_types = null
  }]

  permissions_config {
    capacity_provider_operator_role_arn = "arn:aws:iam::123456789012:role/lambda"
  }

  vpc_config {
    security_group_ids = ["sg-0123456789abcdef0"]
    subnet_ids         = ["subnet-0123456789abcdef0"]
  }
}
