variable "zones" {
  type = list(string)
}

resource "aws_subnet" "private" {
  count             = length(var.zones)
  vpc_id            = "vpc-00000000000000000"
  cidr_block        = "10.0.${count.index}.0/24"
  availability_zone = var.zones[count.index]
}

output "private_subnets" {
  value = aws_subnet.private[*].id
}
