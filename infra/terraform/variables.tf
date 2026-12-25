variable "project" {
  type    = string
  default = "sebastienfr-playlist"
}

variable "region" {
  type    = string
  default = "europe-west1"
}

variable "domain" {
  description = "Domain name of the game. Empty: the Cloud Run address."
  type        = string
  default     = "playlist.sebastienfr.fr"
}

variable "spotify_client_id" {
  description = "Public identifier of the Spotify app."
  type        = string
  default     = "d5b815f875cc406aa3b06c2ea58335e9"
}

variable "photo_days" {
  description = "Days before a player's photo is deleted."
  type        = number
  default     = 365
}

variable "github_repository_id" {
  description = "Numeric identifier of sebastienfr/playlist, the only repository allowed to release."
  type        = string
  default     = "1510456380"
}
