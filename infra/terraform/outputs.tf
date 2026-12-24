output "public_origin" {
  value = local.public_origin
}

output "spotify_redirect_uri" {
  description = "To add to the Spotify app."
  value       = "${local.public_origin}/callback"
}

output "dns_records" {
  description = "To add at the registrar."
  value       = flatten([for m in google_cloud_run_domain_mapping.game : m.status[*].resource_records])
}
