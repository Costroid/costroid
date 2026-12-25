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

# The plan reads each image, so it holds the root volume and the operating
# system of what is made from it. The images are invented.
data "aws_ami" "all" {
  for_each    = toset(["linux", "windows", "database", "sold"])
  most_recent = true
  owners      = ["self"]

  filter {
    name   = "name"
    values = [each.key]
  }
}

resource "aws_subnet" "app" {
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.0.0/24"
  availability_zone = "eu-central-1a"
}

# The whole root volume is the image's: 8 GB of gp3, on Linux.
resource "aws_instance" "linux" {
  ami           = data.aws_ami.all["linux"].id
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.app.id
}

# 30 GB of gp2, and the hours of Windows.
resource "aws_instance" "windows" {
  ami           = data.aws_ami.all["windows"].id
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.app.id
}

# The configuration states a size and no type, so the type is the image's.
resource "aws_instance" "sized" {
  ami           = data.aws_ami.all["linux"].id
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.app.id

  root_block_device {
    volume_size = 50
  }
}

# The image's volume has 4,000 IOPS and 250 MB/s, and the configuration states
# neither, so the plan does not tell whether this one has them.
resource "aws_instance" "sized_fast" {
  ami           = data.aws_ami.all["database"].id
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.app.id

  root_block_device {
    volume_size = 60
  }
}

# The image's seller has a price of its own for the software.
resource "aws_spot_instance_request" "sold" {
  ami           = data.aws_ami.all["sold"].id
  instance_type = "m7i.large"
  subnet_id     = aws_subnet.app.id
}

resource "aws_launch_template" "database" {
  name          = "database"
  image_id      = data.aws_ami.all["database"].id
  instance_type = "m7i.large"
}

# Three times 40 GB with 1,000 IOPS and 125 MB/s past what gp3 includes.
resource "aws_autoscaling_group" "database" {
  name                = "database"
  min_size            = 3
  max_size            = 3
  desired_capacity    = 3
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id      = aws_launch_template.database.id
    version = "$Latest"
  }
}

# The template states a volume of the image's root device, so that is the root
# volume and the image's is not there.
resource "aws_launch_template" "stated" {
  name          = "stated"
  image_id      = data.aws_ami.all["linux"].id
  instance_type = "m7i.large"

  block_device_mappings {
    device_name = "/dev/xvda"
    ebs {
      volume_size = 20
      volume_type = "gp3"
    }
  }
}

resource "aws_autoscaling_group" "stated" {
  name                = "stated"
  min_size            = 2
  max_size            = 2
  desired_capacity    = 2
  vpc_zone_identifier = [aws_subnet.app.id]

  launch_template {
    id      = aws_launch_template.stated.id
    version = "$Latest"
  }
}

resource "aws_launch_configuration" "old" {
  name          = "old"
  image_id      = data.aws_ami.all["windows"].id
  instance_type = "m7i.large"
}

resource "aws_autoscaling_group" "old" {
  name                 = "old"
  min_size             = 1
  max_size             = 1
  desired_capacity     = 1
  vpc_zone_identifier  = [aws_subnet.app.id]
  launch_configuration = aws_launch_configuration.old.name
}

resource "aws_eks_node_group" "own_image" {
  cluster_name    = "shop"
  node_group_name = "own-image"
  node_role_arn   = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids      = [aws_subnet.app.id]

  launch_template {
    id      = aws_launch_template.nodes.id
    version = "$Latest"
  }

  scaling_config {
    desired_size = 2
    max_size     = 2
    min_size     = 2
  }
}

resource "aws_launch_template" "nodes" {
  name          = "nodes"
  image_id      = data.aws_ami.all["linux"].id
  instance_type = "m7i.large"
}
