output "instance_id" {
  value = aws_instance.shipyard.id
}

output "public_ip" {
  value = aws_eip.shipyard.public_ip
}

output "microvm_build_role_arn" {
  value = aws_iam_role.microvm_build.arn
}

output "release_bucket" {
  value = aws_s3_bucket.releases.bucket
}

output "agent_cluster" {
  value = aws_ecs_cluster.agents.name
}

output "agent_subnets" {
  value = sort(data.aws_subnets.agents.ids)
}

output "agent_security_group" {
  value = aws_security_group.agents.id
}

output "agent_execution_role_arn" {
  value = aws_iam_role.agent_execution.arn
}

output "agent_log_group" {
  value = aws_cloudwatch_log_group.agents.name
}

output "efs_id" {
  value = aws_efs_file_system.workspace.id
}

output "agent_ecr_repository" {
  value = aws_ecr_repository.agent.repository_url
}
