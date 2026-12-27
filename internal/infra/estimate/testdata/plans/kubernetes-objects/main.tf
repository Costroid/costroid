terraform {
  required_providers {
    kubernetes = { source = "hashicorp/kubernetes", version = "2.38.0" }
    helm       = { source = "hashicorp/helm", version = "3.1.1" }
  }
}

# No cluster: a plan of new objects asks it for nothing.
provider "kubernetes" {
  host = "https://127.0.0.1:1"
}

provider "helm" {
  kubernetes = {
    host = "https://127.0.0.1:1"
  }
}

resource "kubernetes_namespace_v1" "shop" {
  metadata {
    name = "shop"
  }
}

resource "kubernetes_secret_v1" "shop" {
  metadata {
    name      = "shop"
    namespace = kubernetes_namespace_v1.shop.metadata[0].name
  }

  data = {
    invented = "invented"
  }
}

resource "kubernetes_service_v1" "inside" {
  metadata {
    name = "inside"
  }

  spec {
    port {
      port = 80
    }
  }
}

resource "kubernetes_service_v1" "outside" {
  metadata {
    name = "outside"
  }

  spec {
    type = "LoadBalancer"

    port {
      port = 80
    }
  }
}

resource "kubernetes_persistent_volume_claim_v1" "data" {
  metadata {
    name = "data"
  }

  spec {
    access_modes = ["ReadWriteOnce"]

    resources {
      requests = {
        storage = "20Gi"
      }
    }
  }
}

resource "kubernetes_deployment_v1" "shop" {
  metadata {
    name = "shop"
  }

  spec {
    replicas = 2

    selector {
      match_labels = {
        app = "shop"
      }
    }

    template {
      metadata {
        labels = {
          app = "shop"
        }
      }

      spec {
        container {
          name  = "shop"
          image = "invented"
        }
      }
    }
  }
}

resource "helm_release" "metrics" {
  name  = "metrics"
  chart = "${path.module}/metrics"
}
