variable "name" {
  type = string
}

variable "instance_types" {
  type = list(string)
}

variable "capacity_type" {
  type = string
}

variable "ami_type" {
  type = string
}

variable "log_group_class" {
  type = string
}

resource "aws_eks_node_group" "this" {
  cluster_name    = "example"
  node_group_name = var.name
  node_role_arn   = "arn:aws:iam::000000000000:role/nodes"
  subnet_ids      = ["subnet-00000000000000001", "subnet-00000000000000002"]
  instance_types  = var.instance_types
  capacity_type   = var.capacity_type
  ami_type        = var.ami_type

  scaling_config {
    desired_size = 2
    max_size     = 4
    min_size     = 1
  }
}

resource "aws_cloudwatch_log_group" "this" {
  name            = var.name
  log_group_class = var.log_group_class
}
