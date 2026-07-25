terraform {
  required_version = ">= 1.5"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 5.0"
    }
  }

  backend "gcs" {
    bucket = "ml-platform-terraform-state"
    prefix = "production"
  }
}

provider "google" {
  project = var.project_id
  region  = var.region
}

variable "project_id" {
  description = "GCP project ID"
  type        = string
}

variable "region" {
  description = "GCP region"
  type        = string
  default     = "us-central1"
}

variable "cluster_name" {
  description = "GKE cluster name"
  type        = string
  default     = "ml-platform-cluster"
}

variable "node_count" {
  description = "Initial node count per zone"
  type        = number
  default     = 2
}

variable "machine_type" {
  description = "GCE machine type for nodes"
  type        = string
  default     = "e2-standard-4"
}

variable "tf_serving_image" {
  description = "TensorFlow Serving Docker image"
  type        = string
  default     = "tensorflow/serving:latest"
}

variable "model_bucket" {
  description = "GCS bucket for TF SavedModel"
  type        = string
  default     = "ml-platform-models"
}

variable "model_name" {
  description = "TF Serving model name"
  type        = string
  default     = "default"
}

# --- GKE Cluster ---

resource "google_container_cluster" "primary" {
  name     = var.cluster_name
  location = var.region

  remove_default_node_pool = true
  initial_node_count       = 1

  ip_allocation_policy {
    cluster_ipv4_cidr_block  = "/16"
    services_ipv4_cidr_block = "/22"
  }

  maintenance_policy {
    recurring_window {
      start_time = "2024-01-01T02:00:00Z"
      end_time   = "2024-01-01T06:00:00Z"
      recurrence = "FREQ=WEEKLY;BYDAY=SA,SU"
    }
  }

  logging_config {
    enable_components = ["SYSTEM_COMPONENTS", "WORKLOADS"]
  }

  monitoring_config {
    enable_components = ["SYSTEM_COMPONENTS"]
    managed_prometheus {
      enabled = true
    }
  }

  security_post_config {
    vulnerability_mode = "VULNERABILITY_BASIC"
  }

  resource_labels = {
    environment = "production"
    team        = "ml-platform"
  }
}

# --- Primary Node Pool ---

resource "google_container_node_pool" "primary_nodes" {
  name       = "primary-pool"
  location   = var.region
  cluster    = google_container_cluster.primary.name
  node_count = var.node_count

  autoscaling {
    min_node_count = 1
    max_node_count = 5
  }

  node_config {
    machine_type = var.machine_type
    disk_size_gb = 100
    disk_type    = "pd-ssd"

    oauth_scopes = [
      "https://www.googleapis.com/auth/cloud-platform",
    ]

    labels = {
      environment = "production"
      role        = "ml-server"
    }

    tags = ["ml-server", "production"]

    shielded_instance_config {
      enable_secure_boot          = true
      enable_integrity_monitoring = true
    }
  }

  management {
    auto_repair  = true
    auto_upgrade = true
  }
}

# --- GPU Node Pool (for TF Serving) ---

resource "google_container_node_pool" "gpu_nodes" {
  name       = "gpu-pool"
  location   = var.region
  cluster    = google_container_cluster.primary.name
  node_count = 0

  autoscaling {
    min_node_count = 0
    max_node_count = 3
  }

  node_config {
    machine_type = "n1-standard-8"
    disk_size_gb = 200
    disk_type    = "pd-ssd"

    guest_accelerator {
      type  = "nvidia-tesla-t4"
      count = 1
    }

    oauth_scopes = [
      "https://www.googleapis.com/auth/cloud-platform",
    ]

    labels = {
      environment = "production"
      role        = "gpu-inference"
      accelerator = "nvidia-tesla-t4"
    }

    tags = ["gpu-node", "production"]

    metadata = {
      disable-legacy-endpoints = "true"
    }
  }

  management {
    auto_repair  = true
    auto_upgrade = true
  }
}

# --- TF Serving Node Pool (CPU) ---

resource "google_container_node_pool" "tf_serving_nodes" {
  name       = "tf-serving-pool"
  location   = var.region
  cluster    = google_container_cluster.primary.name
  node_count = 0

  autoscaling {
    min_node_count = 0
    max_node_count = 4
  }

  node_config {
    machine_type = "n1-standard-4"
    disk_size_gb = 100
    disk_type    = "pd-ssd"

    oauth_scopes = [
      "https://www.googleapis.com/auth/cloud-platform",
    ]

    labels = {
      environment = "production"
      role        = "tf-serving"
    }

    tags = ["tf-serving", "production"]

    metadata = {
      disable-legacy-endpoints = "true"
    }
  }

  management {
    auto_repair  = true
    auto_upgrade = true
  }
}

# --- Cloud SQL (PostgreSQL) ---

resource "google_sql_database_instance" "main" {
  name             = "ml-platform-db"
  database_version = "POSTGRES_15"
  region           = var.region

  settings {
    tier              = "db-custom-2-4096"
    availability_type = "REGIONAL"

    disk_size       = 20
    disk_type       = "PD_SSD"
    disk_autoresize = true

    backup_configuration {
      enabled                          = true
      start_time                       = "03:00"
      point_in_time_recovery_enabled = true
    }

    ip_configuration {
      ipv4_enabled    = false
      private_network = "projects/${var.project_id}/global/networks/default"
    }

    database_flags {
      name  = "max_connections"
      value = "200"
    }
  }
}

resource "google_sql_database" "main" {
  name     = "mlplatform"
  instance = google_sql_database_instance.main.name
}

# --- Redis (Memorystore) ---

resource "google_redis_instance" "cache" {
  name           = "ml-platform-cache"
  tier           = "BASIC"
  memory_size_gb = 2

  region = var.region

  redis_version = "REDIS_7_0"
  display_name  = "ML Platform Cache"

  auth_enabled = true

  labels = {
    environment = "production"
  }
}

# --- GCS Bucket for TF Models ---

resource "google_storage_bucket" "models" {
  name          = var.model_bucket
  location      = var.region
  storage_class = "STANDARD"

  uniform_bucket_level_access = true

  versioning {
    enabled = true
  }

  lifecycle_rule {
    condition {
      age = 90
    }
    action {
      type = "Delete"
    }
  }

  labels = {
    environment = "production"
    purpose     = "ml-models"
  }
}

# --- IAM ---

resource "google_service_account" "ml_server" {
  account_id   = "ml-server-sa"
  display_name = "ML Server Service Account"
}

resource "google_service_account" "tf_serving" {
  account_id   = "tf-serving-sa"
  display_name = "TF Serving Service Account"
}

resource "google_project_iam_member" "ml_server_roles" {
  for_each = toset([
    "roles/container.developer",
    "roles/cloudsql.client",
    "roles/redis.editor",
    "roles/monitoring.metricWriter",
    "roles/logging.logWriter",
    "roles/storage.objectViewer",
  ])

  project = var.project_id
  role    = each.value
  member  = "serviceAccount:${google_service_account.ml_server.email}"
}

resource "google_project_iam_member" "tf_serving_roles" {
  for_each = toset([
    "roles/container.developer",
    "roles/monitoring.metricWriter",
    "roles/logging.logWriter",
    "roles/storage.objectViewer",
  ])

  project = var.project_id
  role    = each.value
  member  = "serviceAccount:${google_service_account.tf_serving.email}"
}

# --- Outputs ---

output "cluster_endpoint" {
  value = google_container_cluster.primary.endpoint
}

output "cluster_ca_certificate" {
  value     = google_container_cluster.primary.master_auth[0].cluster_ca_certificate
  sensitive = true
}

output "cloud_sql_connection_name" {
  value = google_sql_database_instance.main.connection_name
}

output "redis_host" {
  value = google_redis_instance.cache.host
}

output "model_bucket_name" {
  value = google_storage_bucket.models.name
}

output "tf_serving_node_pool_name" {
  value = google_container_node_pool.tf_serving_nodes.name
}
