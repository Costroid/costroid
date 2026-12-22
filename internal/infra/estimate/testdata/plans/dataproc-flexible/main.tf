terraform {
  required_providers {
    google = { source = "hashicorp/google", version = "8.12.0" }
  }
}

# No Google account: an invented token, which a plan with -refresh=false
# never sends.
provider "google" {
  project      = "costroid-example"
  region       = "europe-west3"
  access_token = "invented-token"
}

# One master and two workers, all of Google's choice.

# The machines are stated by their cores and not by a type.
resource "google_dataproc_cluster" "flexible" {
  name   = "flexible"
  region = "europe-west3"
  cluster_config {
    master_flexible_config {
      core_count = 8
    }
  }
}
