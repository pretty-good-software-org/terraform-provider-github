resource "github_enterprise_audit_log_stream" "s3" {
  enterprise  = "my-enterprise"
  enabled     = true
  stream_type = "Amazon S3"

  amazon_s3_oidc {
    bucket   = "my-audit-logs-bucket"
    region   = "us-east-1"
    arn_role = "arn:aws:iam::123456789012:role/github-audit-log-stream"
  }
}
