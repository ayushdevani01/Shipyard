data "aws_caller_identity" "current" {}

data "aws_vpc" "default" {
  default = true
}

data "aws_subnets" "default" {
  filter {
    name   = "vpc-id"
    values = [data.aws_vpc.default.id]
  }
  filter {
    name   = "availability-zone"
    values = [var.availability_zone]
  }
}

data "aws_ssm_parameter" "ubuntu_ami" {
  name = "/aws/service/canonical/ubuntu/server/24.04/stable/current/amd64/hvm/ebs-gp3/ami-id"
}

data "cloudflare_zone" "this" {
  name = var.domain
}

data "cloudflare_ip_ranges" "cf" {}

locals {
  account_id     = data.aws_caller_identity.current.account_id
  release_bucket = "shipyard-releases-${local.account_id}"
}

# ---------------------------------------------------------------------------
# Release artifacts bucket (private). Used to ship builds to the instance.
# ---------------------------------------------------------------------------
resource "aws_s3_bucket" "releases" {
  bucket = local.release_bucket
}

resource "aws_s3_bucket_public_access_block" "releases" {
  bucket                  = aws_s3_bucket.releases.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_lifecycle_configuration" "releases" {
  bucket = aws_s3_bucket.releases.id

  rule {
    id     = "expire-old-releases"
    status = "Enabled"
    filter {}
    expiration {
      days = 30
    }
  }
}

# ---------------------------------------------------------------------------
# Instance role: SSM Session/Run Command, read releases, read /shipyard/* params.
# No KMS or S3 data access: the app uses a local AES key and the EBS disk.
# ---------------------------------------------------------------------------
data "aws_iam_policy_document" "assume_ec2" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ec2.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "instance" {
  name               = "shipyard-instance"
  assume_role_policy = data.aws_iam_policy_document.assume_ec2.json
}

resource "aws_iam_role_policy_attachment" "ssm_core" {
  role       = aws_iam_role.instance.name
  policy_arn = "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"
}

data "aws_iam_policy_document" "instance" {
  statement {
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.releases.arn}/*"]
  }
  statement {
    actions   = ["ssm:GetParameter", "ssm:GetParameters", "ssm:GetParametersByPath"]
    resources = ["arn:aws:ssm:${var.region}:${local.account_id}:parameter/shipyard/*"]
  }
  statement {
    actions   = ["kms:Decrypt"]
    resources = ["*"]
    condition {
      test     = "StringEquals"
      variable = "kms:ViaService"
      values   = ["ssm.${var.region}.amazonaws.com"]
    }
  }
}

resource "aws_iam_role_policy" "instance" {
  name   = "shipyard-instance"
  role   = aws_iam_role.instance.id
  policy = data.aws_iam_policy_document.instance.json
}

resource "aws_iam_instance_profile" "instance" {
  name = "shipyard-instance"
  role = aws_iam_role.instance.name
}

# ---------------------------------------------------------------------------
# Network: only Cloudflare can reach 443. No SSH; use SSM.
# ---------------------------------------------------------------------------
resource "aws_security_group" "web" {
  name        = "shipyard-web"
  description = "HTTPS from Cloudflare only"
  vpc_id      = data.aws_vpc.default.id

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_vpc_security_group_ingress_rule" "https_from_cloudflare" {
  for_each          = toset(data.cloudflare_ip_ranges.cf.ipv4_cidr_blocks)
  security_group_id = aws_security_group.web.id
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
  cidr_ipv4         = each.value
  description       = "Cloudflare"
}

# ---------------------------------------------------------------------------
# Instance
# ---------------------------------------------------------------------------
resource "aws_instance" "shipyard" {
  ami                    = data.aws_ssm_parameter.ubuntu_ami.value
  instance_type          = var.instance_type
  subnet_id              = data.aws_subnets.default.ids[0]
  vpc_security_group_ids = [aws_security_group.web.id]
  iam_instance_profile   = aws_iam_instance_profile.instance.name
  user_data              = file("${path.module}/userdata.sh")

  # Burst credits only, so a build can never produce a surprise "unlimited" bill.
  credit_specification {
    cpu_credits = "standard"
  }

  metadata_options {
    http_endpoint               = "enabled"
    http_tokens                 = "required"
    http_put_response_hop_limit = 1
  }

  root_block_device {
    volume_type = "gp3"
    volume_size = var.root_volume_gb
    encrypted   = true
  }

  tags = {
    Name = "shipyard"
  }

  lifecycle {
    ignore_changes = [ami, user_data]
  }
}

resource "aws_eip" "shipyard" {
  domain = "vpc"
  tags = {
    Name = "shipyard"
  }
}

resource "aws_eip_association" "shipyard" {
  instance_id   = aws_instance.shipyard.id
  allocation_id = aws_eip.shipyard.id
}

# ---------------------------------------------------------------------------
# Cloudflare DNS. The Vercel frontend uses DNS-only records; project hosts stay
# proxied to AWS. Remove duplicate parking records separately: allow_overwrite
# adopts a record but does not remove other A/AAAA records for the same hostname.
# MX/TXT email records are not managed here.
# ---------------------------------------------------------------------------
resource "cloudflare_record" "apex" {
  zone_id         = data.cloudflare_zone.this.id
  name            = "@"
  type            = var.frontend_vercel_cname != "" ? "CNAME" : "A"
  content         = var.frontend_vercel_cname != "" ? var.frontend_vercel_cname : aws_eip.shipyard.public_ip
  proxied         = var.frontend_vercel_cname == ""
  allow_overwrite = true
}

resource "cloudflare_record" "wildcard" {
  zone_id         = data.cloudflare_zone.this.id
  name            = "*"
  type            = "A"
  content         = aws_eip.shipyard.public_ip
  proxied         = true
  allow_overwrite = true
}

# Public origin for Vercel's same-origin API and GitHub OAuth rewrites.
resource "cloudflare_record" "api" {
  zone_id         = data.cloudflare_zone.this.id
  name            = "api"
  type            = "A"
  content         = aws_eip.shipyard.public_ip
  proxied         = true
  allow_overwrite = true
}

resource "cloudflare_record" "www" {
  zone_id         = data.cloudflare_zone.this.id
  name            = "www"
  type            = var.frontend_vercel_cname != "" ? "CNAME" : "A"
  content         = var.frontend_vercel_cname != "" ? var.frontend_vercel_cname : aws_eip.shipyard.public_ip
  proxied         = var.frontend_vercel_cname == ""
  allow_overwrite = true
}
