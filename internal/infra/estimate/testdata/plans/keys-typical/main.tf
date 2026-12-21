terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "6.75.0" }
  }
}

provider "aws" {
  region                      = "eu-central-1"
  access_key                  = "invented"
  secret_key                  = "invented"
  skip_credentials_validation = true
  skip_requesting_account_id  = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
}

resource "aws_kms_key" "data" {
  description         = "data"
  enable_key_rotation = true
  multi_region        = true
}

resource "aws_kms_key" "old" {
  description         = "old"
  enable_key_rotation = true
}

resource "aws_kms_key" "signing" {
  description              = "signing"
  key_usage                = "SIGN_VERIFY"
  customer_master_key_spec = "ECC_NIST_P256"
  multi_region             = true
}

resource "aws_kms_replica_key" "curve" {
  description     = "curve"
  primary_key_arn = aws_kms_key.signing.arn
}

resource "aws_kms_key" "tokens" {
  description              = "tokens"
  key_usage                = "SIGN_VERIFY"
  customer_master_key_spec = "RSA_2048"
}

resource "aws_kms_key" "mac" {
  description              = "mac"
  key_usage                = "GENERATE_VERIFY_MAC"
  customer_master_key_spec = "HMAC_256"
  multi_region             = true
}

resource "aws_kms_replica_key" "mac" {
  description     = "mac"
  primary_key_arn = aws_kms_key.mac.arn
}

# Its material is in a key store of the account's own.
resource "aws_kms_key" "store" {
  description         = "store"
  custom_key_store_id = "cks-00000000000000001"
}

resource "aws_kms_replica_key" "data" {
  description     = "data"
  primary_key_arn = aws_kms_key.data.arn
}

resource "aws_kms_key" "global_signing" {
  description              = "global signing"
  key_usage                = "SIGN_VERIFY"
  customer_master_key_spec = "RSA_2048"
  multi_region             = true
}

resource "aws_kms_replica_key" "signing" {
  description     = "signing"
  primary_key_arn = aws_kms_key.global_signing.arn
}

# Its primary is made outside the plan, which so does not tell its kind.
resource "aws_kms_replica_key" "elsewhere" {
  description     = "elsewhere"
  primary_key_arn = "arn:aws:kms:eu-west-1:000000000000:key/mrk-00000000000000000000000000000001"
}

resource "aws_kms_external_key" "imported" {
  description  = "imported"
  multi_region = true
}

resource "aws_kms_external_key" "imported_signing" {
  description = "imported signing"
  key_usage   = "SIGN_VERIFY"
  key_spec    = "ECC_NIST_P384"

  multi_region = true
}

resource "aws_kms_replica_external_key" "imported_signing" {
  description     = "imported signing"
  primary_key_arn = aws_kms_external_key.imported_signing.arn
}

resource "aws_kms_external_key" "imported_mac" {
  description  = "imported mac"
  key_usage    = "GENERATE_VERIFY_MAC"
  key_spec     = "HMAC_384"
  multi_region = true
}

resource "aws_kms_replica_external_key" "imported_mac" {
  description     = "imported mac"
  primary_key_arn = aws_kms_external_key.imported_mac.arn
}

resource "aws_kms_replica_external_key" "imported" {
  description     = "imported"
  primary_key_arn = aws_kms_external_key.imported.arn
}

resource "aws_kms_external_key" "global_signing" {
  description  = "global signing"
  key_usage    = "SIGN_VERIFY"
  key_spec     = "RSA_2048"
  multi_region = true
}

resource "aws_kms_replica_external_key" "global_signing" {
  description     = "global signing"
  primary_key_arn = aws_kms_external_key.global_signing.arn
}

resource "aws_secretsmanager_secret" "database" {
  name = "database"
}

resource "aws_secretsmanager_secret" "shared" {
  name = "shared"

  replica {
    region = "eu-west-1"
  }
}
