# Per-project agent compute on ECS Fargate (SHIPYARD_MICROVM_BACKEND=fargate).
# Each project runs in its own Fargate task (a Firecracker microVM with a private
# IP). Project files live on EFS, mounted into the task through a per-project
# access point, and also mounted on the EC2 box so the API can seed and read them.

data "aws_subnets" "agents" {
  filter {
    name   = "vpc-id"
    values = [data.aws_vpc.default.id]
  }
  filter {
    name   = "availability-zone"
    values = ["${var.region}a", "${var.region}b", "${var.region}c"]
  }
  filter {
    name   = "default-for-az"
    values = ["true"]
  }
}

# ---------------------------------------------------------------------------
# Network: tasks accept traffic only from the control-plane instance.
# ---------------------------------------------------------------------------
resource "aws_security_group" "agents" {
  name        = "shipyard-agents"
  description = "Agent tasks: reachable only from the Shipyard instance"
  vpc_id      = data.aws_vpc.default.id

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_vpc_security_group_ingress_rule" "agents_from_instance" {
  security_group_id            = aws_security_group.agents.id
  referenced_security_group_id = aws_security_group.web.id
  ip_protocol                  = "tcp"
  from_port                    = 0
  to_port                      = 65535
  description                  = "daemon gRPC, hooks and dev-server ports from the control plane"
}

resource "aws_security_group" "efs" {
  name        = "shipyard-efs"
  description = "NFS from the Shipyard instance and agent tasks"
  vpc_id      = data.aws_vpc.default.id
}

resource "aws_vpc_security_group_ingress_rule" "efs_from_instance" {
  security_group_id            = aws_security_group.efs.id
  referenced_security_group_id = aws_security_group.web.id
  ip_protocol                  = "tcp"
  from_port                    = 2049
  to_port                      = 2049
}

resource "aws_vpc_security_group_ingress_rule" "efs_from_agents" {
  security_group_id            = aws_security_group.efs.id
  referenced_security_group_id = aws_security_group.agents.id
  ip_protocol                  = "tcp"
  from_port                    = 2049
  to_port                      = 2049
}

# ---------------------------------------------------------------------------
# Storage: one EFS file system, one directory (and access point) per project.
# ---------------------------------------------------------------------------
resource "aws_efs_file_system" "workspace" {
  encrypted       = true
  throughput_mode = "elastic"

  lifecycle_policy {
    transition_to_ia = "AFTER_30_DAYS"
  }

  tags = {
    Name = "shipyard-workspace"
  }
}

resource "aws_efs_mount_target" "workspace" {
  for_each        = toset(data.aws_subnets.agents.ids)
  file_system_id  = aws_efs_file_system.workspace.id
  subnet_id       = each.value
  security_groups = [aws_security_group.efs.id]
}

# ---------------------------------------------------------------------------
# Image registry, cluster and logs.
# ---------------------------------------------------------------------------
resource "aws_ecr_repository" "agent" {
  name                 = "shipyard-agent"
  image_tag_mutability = "MUTABLE"
  force_delete         = true

  image_scanning_configuration {
    scan_on_push = true
  }
}

resource "aws_ecr_lifecycle_policy" "agent" {
  repository = aws_ecr_repository.agent.name
  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "keep the 5 newest images"
      selection    = { tagStatus = "any", countType = "imageCountMoreThan", countNumber = 5 }
      action       = { type = "expire" }
    }]
  })
}

resource "aws_ecs_cluster" "agents" {
  name = "shipyard"
}

resource "aws_cloudwatch_log_group" "agents" {
  name              = "/shipyard/agents"
  retention_in_days = 7
}

# Execution role: pull the image and write logs. Tasks get NO task role, so the
# agent code has no AWS credentials at all.
data "aws_iam_policy_document" "ecs_tasks_assume" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ecs-tasks.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "agent_execution" {
  name               = "shipyard-agent-execution"
  assume_role_policy = data.aws_iam_policy_document.ecs_tasks_assume.json
}

resource "aws_iam_role_policy_attachment" "agent_execution" {
  role       = aws_iam_role.agent_execution.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

# ---------------------------------------------------------------------------
# What the Shipyard instance may do to run those tasks.
# ---------------------------------------------------------------------------
data "aws_iam_policy_document" "instance_agents" {
  statement {
    sid       = "TaskDefinitions"
    actions   = ["ecs:RegisterTaskDefinition", "ecs:DeregisterTaskDefinition", "ecs:DescribeTaskDefinition"]
    resources = ["*"]
  }
  statement {
    sid       = "RunAgentTasks"
    actions   = ["ecs:RunTask"]
    resources = ["arn:aws:ecs:${var.region}:${local.account_id}:task-definition/shipyard-agent-*:*"]
    condition {
      test     = "ArnEquals"
      variable = "ecs:cluster"
      values   = [aws_ecs_cluster.agents.arn]
    }
  }
  statement {
    sid       = "ManageAgentTasks"
    actions   = ["ecs:StopTask", "ecs:DescribeTasks", "ecs:TagResource"]
    resources = ["arn:aws:ecs:${var.region}:${local.account_id}:task/${aws_ecs_cluster.agents.name}/*"]
  }
  statement {
    sid       = "ListAgentTasks"
    actions   = ["ecs:ListTasks"]
    resources = ["*"]
    condition {
      test     = "ArnEquals"
      variable = "ecs:cluster"
      values   = [aws_ecs_cluster.agents.arn]
    }
  }
  statement {
    sid       = "PassExecutionRole"
    actions   = ["iam:PassRole"]
    resources = [aws_iam_role.agent_execution.arn]
    condition {
      test     = "StringEquals"
      variable = "iam:PassedToService"
      values   = ["ecs-tasks.amazonaws.com"]
    }
  }
  statement {
    sid       = "ProjectAccessPoints"
    actions   = ["elasticfilesystem:CreateAccessPoint", "elasticfilesystem:DescribeAccessPoints", "elasticfilesystem:DeleteAccessPoint", "elasticfilesystem:TagResource"]
    resources = [aws_efs_file_system.workspace.arn, "arn:aws:elasticfilesystem:${var.region}:${local.account_id}:access-point/*"]
  }
  statement {
    sid       = "EcrLogin"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"]
  }
  statement {
    sid = "EcrPush"
    actions = [
      "ecr:BatchCheckLayerAvailability", "ecr:InitiateLayerUpload", "ecr:UploadLayerPart",
      "ecr:CompleteLayerUpload", "ecr:PutImage", "ecr:BatchGetImage", "ecr:GetDownloadUrlForLayer",
    ]
    resources = [aws_ecr_repository.agent.arn]
  }
}

resource "aws_iam_role_policy" "instance_agents" {
  name   = "shipyard-instance-agents"
  role   = aws_iam_role.instance.id
  policy = data.aws_iam_policy_document.instance_agents.json
}
