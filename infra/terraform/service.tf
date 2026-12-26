locals {
  service       = "playlist"
  run_origin    = "https://${local.service}-${data.google_project.this.number}.${var.region}.run.app"
  public_origin = var.domain != "" ? "https://${var.domain}" : local.run_origin
}

resource "google_artifact_registry_repository" "images" {
  repository_id = local.service
  location      = var.region
  format        = "DOCKER"

  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions {
      keep_count = 5
    }
  }
  cleanup_policies {
    id     = "delete-others"
    action = "DELETE"
    condition {
      older_than = "2592000s"
    }
  }

  depends_on = [google_project_service.enabled]
}

resource "google_service_account" "server" {
  account_id   = "playlist-server"
  display_name = "Playlist server"
}

resource "google_service_account" "build" {
  account_id   = "playlist-build"
  display_name = "Playlist image builds"
}

resource "google_project_iam_member" "server_firestore" {
  project = var.project
  role    = "roles/datastore.user"
  member  = google_service_account.server.member
}

resource "google_storage_bucket_iam_member" "server_photos" {
  bucket = google_storage_bucket.photos.name
  role   = "roles/storage.objectUser"
  member = google_service_account.server.member
}

resource "google_secret_manager_secret_iam_member" "server_spotify" {
  secret_id = google_secret_manager_secret.spotify.id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.server.member
}

resource "google_project_iam_member" "build" {
  project = var.project
  role    = "roles/cloudbuild.builds.builder"
  member  = google_service_account.build.member
}

resource "google_cloud_run_v2_service" "playlist" {
  name                = local.service
  location            = var.region
  deletion_protection = true

  scaling {
    min_instance_count = 0
  }

  template {
    service_account = google_service_account.server.email
    # Live pages hold one request each: an hour is the longest Cloud Run allows.
    timeout                          = "3600s"
    max_instance_request_concurrency = 500

    scaling {
      min_instance_count = 0
      max_instance_count = 1
    }

    containers {
      # Replaced by each release.
      image = "us-docker.pkg.dev/cloudrun/container/hello"

      resources {
        limits = {
          cpu    = "1"
          memory = "512Mi"
        }
      }

      env {
        name  = "ENV"
        value = "prod"
      }
      env {
        name  = "GOOGLE_CLOUD_PROJECT"
        value = var.project
      }
      env {
        name  = "PUBLIC_ORIGIN"
        value = local.public_origin
      }
      env {
        name  = "PHOTO_BUCKET"
        value = google_storage_bucket.photos.name
      }
      env {
        name  = "SPOTIFY_CLIENT_ID"
        value = var.spotify_client_id
      }
      env {
        name = "SPOTIFY_CLIENT_SECRET"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.spotify.secret_id
            version = "latest"
          }
        }
      }
    }
  }

  lifecycle {
    ignore_changes = [client, client_version, template[0].revision, template[0].containers[0].image]
  }

  depends_on = [google_secret_manager_secret_iam_member.server_spotify, google_project_service.enabled]
}

resource "google_cloud_run_v2_service_iam_member" "public" {
  name     = google_cloud_run_v2_service.playlist.name
  location = var.region
  role     = "roles/run.invoker"
  member   = "allUsers"
}

resource "google_cloud_run_domain_mapping" "game" {
  count    = var.domain != "" ? 1 : 0
  name     = var.domain
  location = var.region

  metadata {
    namespace = var.project
  }

  spec {
    route_name = google_cloud_run_v2_service.playlist.name
  }
}
