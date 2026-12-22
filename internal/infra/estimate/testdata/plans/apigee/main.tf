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

# Its output is known only after the apply.
resource "terraform_data" "later" {
  input = "later"
}

resource "google_apigee_organization" "main" {
  project_id          = "costroid-main"
  analytics_region    = "europe-west3"
  disable_vpc_peering = true
  billing_type        = "PAYG"
}

resource "google_apigee_organization" "unstated" {
  project_id          = "costroid-unstated"
  analytics_region    = "europe-west3"
  disable_vpc_peering = true

}

resource "google_apigee_organization" "trial" {
  project_id          = "costroid-trial"
  analytics_region    = "europe-west3"
  disable_vpc_peering = true
  billing_type        = "EVALUATION"
}

resource "google_apigee_organization" "contract" {
  project_id          = "costroid-contract"
  analytics_region    = "europe-west3"
  disable_vpc_peering = true
  billing_type        = "SUBSCRIPTION"
}

resource "google_apigee_organization" "hybrid" {
  project_id          = "costroid-hybrid"
  analytics_region    = "europe-west3"
  disable_vpc_peering = true
  runtime_type        = "HYBRID"
}

resource "google_apigee_organization" "later" {
  project_id          = "costroid-later"
  analytics_region    = "europe-west3"
  disable_vpc_peering = true
  billing_type        = terraform_data.later.output
}

resource "google_apigee_environment" "undecided" {
  name   = "undecided"
  org_id = google_apigee_organization.later.id
  type   = "BASE"

}

resource "google_apigee_environment" "hybrid" {
  name   = "hybrid"
  org_id = google_apigee_organization.hybrid.id
  type   = "BASE"

}

resource "google_apigee_environment" "outside" {
  name   = "outside"
  org_id = "organizations/costroid-other"
  type   = "BASE"

}

resource "google_apigee_instance" "frankfurt" {
  name     = "frankfurt"
  location = "europe-west3"
  org_id   = google_apigee_organization.main.id
}

resource "google_apigee_instance" "zurich" {
  name     = "zurich"
  location = "europe-west6"
  org_id   = google_apigee_organization.main.id
}

resource "google_apigee_environment" "test" {
  name   = "test"
  org_id = google_apigee_organization.main.id
  type   = "BASE"

}

resource "google_apigee_environment" "stage" {
  name   = "stage"
  org_id = google_apigee_organization.main.id
  type   = "INTERMEDIATE"

}

resource "google_apigee_environment" "live" {
  name   = "live"
  org_id = google_apigee_organization.main.id
  type   = "COMPREHENSIVE"

}

resource "google_apigee_environment" "busy" {
  name   = "busy"
  org_id = google_apigee_organization.main.id
  type   = "COMPREHENSIVE"

}

resource "google_apigee_environment" "remote" {
  name   = "remote"
  org_id = google_apigee_organization.unstated.id
  type   = "INTERMEDIATE"

}

resource "google_apigee_environment" "untyped" {
  name   = "untyped"
  org_id = google_apigee_organization.main.id

}

resource "google_apigee_environment" "later" {
  name   = "later"
  org_id = google_apigee_organization.main.id
  type   = terraform_data.later.output

}

resource "google_apigee_environment" "trial" {
  name   = "trial"
  org_id = google_apigee_organization.trial.id
  type   = "BASE"

}

resource "google_apigee_environment" "contract" {
  name   = "contract"
  org_id = google_apigee_organization.contract.id
  type   = "COMPREHENSIVE"

}

resource "google_apigee_instance_attachment" "stage" {
  instance_id = google_apigee_instance.frankfurt.id
  environment = google_apigee_environment.stage.name
}

resource "google_apigee_instance_attachment" "live_a" {
  instance_id = google_apigee_instance.frankfurt.id
  environment = google_apigee_environment.live.name
}

resource "google_apigee_instance_attachment" "live_b" {
  instance_id = google_apigee_instance.zurich.id
  environment = google_apigee_environment.live.name
}

resource "google_apigee_environment_addons_config" "live" {
  env_id            = google_apigee_environment.live.id
  analytics_enabled = true
}

resource "google_apigee_environment_addons_config" "test" {
  env_id            = google_apigee_environment.test.id
  analytics_enabled = false
}

resource "google_apigee_addons_config" "main" {
  org = "costroid-main"
  addons_config {
    api_security_config {
      enabled = true
    }
    monetization_config {
      enabled = true
    }
  }
}

resource "google_apigee_addons_config" "off" {
  org = "costroid-unstated"
  addons_config {
    api_security_config {
      enabled = false
    }
  }
}

resource "google_apigee_addons_config" "ops" {
  org = "costroid-ops"
  addons_config {
    advanced_api_ops_config {
      enabled = true
    }
  }
}

resource "google_apigee_addons_config" "flows" {
  org = "costroid-flows"
  addons_config {
    integration_config {
      enabled = true
    }
  }
}

resource "google_apigee_addons_config" "connect" {
  org = "costroid-connect"
  addons_config {
    connectors_platform_config {
      enabled = true
    }
  }
}

resource "google_apigee_environment_addons_config" "stage" {
  env_id = google_apigee_environment.stage.id
}

resource "google_apigee_envgroup" "main" {
  name      = "main"
  org_id    = google_apigee_organization.main.id
  hostnames = ["api.example.com"]
}
