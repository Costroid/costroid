variable "name" {
  type = string
}

variable "groups" {
  type = any
}

variable "defaults" {
  type    = any
  default = {}
}

locals {
  create = length(var.groups) > 0
}

module "nodes" {
  source   = "./nodes"
  for_each = { for name, group in var.groups : name => group if local.create }

  name            = "${var.name}-${each.key}"
  instance_types  = each.value.instance_types
  capacity_type   = try(each.value.capacity_type, var.defaults.capacity_type, null)
  ami_type        = try(each.value.ami_type, var.defaults.ami_type, null)
  log_group_class = try(each.value.log_group_class, var.defaults.log_group_class, null)
}
