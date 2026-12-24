resource "google_firestore_database" "playlist" {
  name                    = "playlist"
  location_id             = var.region
  type                    = "FIRESTORE_NATIVE"
  delete_protection_state = "DELETE_PROTECTION_ENABLED"

  depends_on = [google_project_service.enabled]
}

# Expired sign-ins and login counters delete themselves; games never do.
resource "google_firestore_field" "expiry" {
  for_each = toset(["sessions", "login_limits"])

  database   = google_firestore_database.playlist.name
  collection = each.key
  field      = "expires_at"

  ttl_config {}
}

resource "google_storage_bucket" "photos" {
  name                        = "${var.project}-photos"
  location                    = var.region
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"

  lifecycle_rule {
    condition {
      age = var.photo_days
    }
    action {
      type = "Delete"
    }
  }

  # A deleted photo is really gone: by default, buckets keep it 7 more days.
  soft_delete_policy {
    retention_duration_seconds = 0
  }

  depends_on = [google_project_service.enabled]
}

# The value is added by hand, so that it never enters the Terraform state.
resource "google_secret_manager_secret" "spotify" {
  secret_id = "spotify-client-secret"

  replication {
    auto {}
  }

  depends_on = [google_project_service.enabled]
}
