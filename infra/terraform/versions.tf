terraform {
  required_version = ">= 1.9"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 8.12"
    }
  }

  # Created by hand before the first init, see the README.
  backend "gcs" {
    bucket = "sebastienfr-playlist-tfstate"
    prefix = "playlist"
  }
}

provider "google" {
  project = var.project
  region  = var.region
}
