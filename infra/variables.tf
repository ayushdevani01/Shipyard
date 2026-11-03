variable "region" {
  type    = string
  default = "us-east-1"
}

variable "availability_zone" {
  description = "us-east-1e does not offer the flex instance types."
  type        = string
  default     = "us-east-1a"
}

variable "domain" {
  type    = string
  default = "ship-yard.page"
}

variable "instance_type" {
  description = "AWS Free plan accounts may only launch free-tier-eligible types (e.g. m7i-flex.large, 8 GB). After upgrading to the paid plan, t3.medium (4 GB) is cheaper."
  type        = string
  default     = "m7i-flex.large"
}

variable "root_volume_gb" {
  type    = number
  default = 40
}
