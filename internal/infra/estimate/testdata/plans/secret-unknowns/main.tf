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

# The secret is not in the plan, so its places are not known.
resource "google_secret_manager_secret_version" "elsewhere" {
  secret      = "projects/costroid-example/secrets/elsewhere"
  secret_data = "invented"
}

# With no use stated. Notices are charged only where a rotation is set.
resource "google_secret_manager_secret" "quiet" {
  secret_id = "quiet"
  replication {
    user_managed {
      replicas { location = "europe-west3" }
    }
  }
  topics {
    name = "projects/costroid-example/topics/rotate"
  }
  rotation {
    rotation_period    = "2592000s"
    next_rotation_time = "2027-01-01T00:00:00Z"
  }
}
