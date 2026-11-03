output "instance_id" {
  value = aws_instance.shipyard.id
}

output "public_ip" {
  value = aws_eip.shipyard.public_ip
}

output "release_bucket" {
  value = aws_s3_bucket.releases.bucket
}
