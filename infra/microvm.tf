# Lambda MicroVMs: build role used by Lambda to read the image zip from S3 and
# write build logs. The images themselves are built by scripts/microvm-image.ps1.

data "aws_iam_policy_document" "microvm_build_assume" {
  statement {
    actions = ["sts:AssumeRole", "sts:TagSession"]
    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "microvm_build" {
  name               = "shipyard-microvm-build"
  assume_role_policy = data.aws_iam_policy_document.microvm_build_assume.json
}

data "aws_iam_policy_document" "microvm_build" {
  statement {
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.releases.arn}/microvm/*"]
  }
  statement {
    actions   = ["logs:CreateLogGroup", "logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["arn:aws:logs:${var.region}:${local.account_id}:log-group:/aws/lambda-microvms/*"]
  }
}

resource "aws_iam_role_policy" "microvm_build" {
  name   = "shipyard-microvm-build"
  role   = aws_iam_role.microvm_build.id
  policy = data.aws_iam_policy_document.microvm_build.json
}

data "aws_iam_policy_document" "instance_microvm" {
  statement {
    actions = [
      "lambda:CreateMicrovmAuthToken",
      "lambda:GetMicrovm",
      "lambda:ResumeMicrovm",
      "lambda:RunMicrovm",
      "lambda:SuspendMicrovm",
      "lambda:TerminateMicrovm",
    ]
    resources = ["arn:aws:lambda:${var.region}:${local.account_id}:microvm-image:shipyard-agent"]
  }
}

resource "aws_iam_role_policy" "instance_microvm" {
  name   = "shipyard-instance-microvm"
  role   = aws_iam_role.instance.id
  policy = data.aws_iam_policy_document.instance_microvm.json
}
