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

# No usage is stated.
resource "google_gke_backup_backup_plan" "main" {
  name     = "main"
  cluster  = "projects/costroid-example/locations/europe-west3/clusters/main"
  location = "europe-west3"

  backup_config {
    include_volume_data = true
    include_secrets     = true
    all_namespaces      = true
  }

  backup_schedule {
    cron_schedule = "0 3 * * *"
  }
}
