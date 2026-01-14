# Shared infrastructure state configuration
# This backend config should be applied after running backend-bootstrap

terraform {
  backend "s3" {
    bucket       = "nutrits-terraform-state"
    key          = "v2/shared/terraform.tfstate"
    region       = "us-east-1"
    use_lockfile = true
    encrypt      = true
  }
}
