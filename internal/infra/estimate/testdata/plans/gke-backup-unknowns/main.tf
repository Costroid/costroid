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

resource "terraform_data" "known_later" {}

# Which namespaces is known after apply.
resource "google_gke_backup_backup_plan" "names" {
  name     = "names"
  cluster  = "projects/costroid-example/locations/europe-west3/clusters/main"
  location = "europe-west3"

  backup_config {
    include_volume_data = true
    include_secrets     = true

    selected_namespaces {
      namespaces = split(",", terraform_data.known_later.id)
    }
  }

  backup_schedule {
    cron_schedule = "0 3 * * *"
  }
}
