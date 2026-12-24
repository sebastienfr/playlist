// Package config loads and validates the server configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

const (
	KeyEnv                 = "ENV"
	KeyPort                = "PORT"
	KeyListenHost          = "LISTEN_HOST"
	KeyPublicOrigin        = "PUBLIC_ORIGIN"
	KeyJoinOrigin          = "JOIN_ORIGIN"
	KeyProject             = "GOOGLE_CLOUD_PROJECT"
	KeyPhotoBucket         = "PHOTO_BUCKET"
	KeyPhotoDir            = "PHOTO_DIR"
	KeyEmulatorHost        = "FIRESTORE_EMULATOR_HOST"
	KeySpotifyClientID     = "SPOTIFY_CLIENT_ID"
	KeySpotifyClientSecret = "SPOTIFY_CLIENT_SECRET"
)

const (
	EnvDev  = "dev"
	EnvProd = "prod"

	Database       = "playlist"
	DefaultProject = "sebastienfr-playlist"
	DefaultPort    = "8080"
	loopback       = "127.0.0.1"
	schemeHTTPS    = "https"
)

type Config struct {
	Env string
	// Address is where the server listens: loopback only in dev unless told otherwise.
	Address string
	// PublicOrigin serves the host's pages and the return from Spotify.
	PublicOrigin string
	// JoinOrigin goes into the QR code; in dev it may be the Mac's LAN address.
	JoinOrigin          string
	Project             string
	PhotoBucket         string
	PhotoDir            string
	SpotifyClientID     string
	SpotifyClientSecret string
}

// SecureCookies is false only when the pages are served over plain HTTP in dev.
func (c Config) SecureCookies() bool { return strings.HasPrefix(c.PublicOrigin, schemeHTTPS+"://") }

// Load refuses any combination that would mix development data with production.
func Load(getenv func(string) string) (Config, error) {
	or := func(key, fallback string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return fallback
	}
	port := or(KeyPort, DefaultPort)
	cfg := Config{
		Env:                 getenv(KeyEnv),
		PublicOrigin:        getenv(KeyPublicOrigin),
		Project:             or(KeyProject, DefaultProject),
		PhotoBucket:         getenv(KeyPhotoBucket),
		PhotoDir:            getenv(KeyPhotoDir),
		SpotifyClientID:     getenv(KeySpotifyClientID),
		SpotifyClientSecret: getenv(KeySpotifyClientSecret),
	}
	required := []string{KeySpotifyClientID, KeySpotifyClientSecret}
	forbidden := []string{}
	switch cfg.Env {
	case EnvDev:
		cfg.Address = net.JoinHostPort(or(KeyListenHost, loopback), port)
		if cfg.PublicOrigin == "" {
			cfg.PublicOrigin = "http://" + net.JoinHostPort(loopback, port)
		}
		required = append(required, KeyEmulatorHost, KeyPhotoDir)
		forbidden = append(forbidden, KeyPhotoBucket)
	case EnvProd:
		cfg.Address = net.JoinHostPort(getenv(KeyListenHost), port)
		required = append(required, KeyPublicOrigin, KeyPhotoBucket)
		forbidden = append(forbidden, KeyEmulatorHost, KeyPhotoDir)
	default:
		return Config{}, fmt.Errorf("%s must be %q or %q", KeyEnv, EnvDev, EnvProd)
	}
	cfg.JoinOrigin = or(KeyJoinOrigin, cfg.PublicOrigin)

	var errs []error
	for _, key := range required {
		if getenv(key) == "" {
			errs = append(errs, fmt.Errorf("%s=%s requires %s", KeyEnv, cfg.Env, key))
		}
	}
	for _, key := range forbidden {
		if getenv(key) != "" {
			errs = append(errs, fmt.Errorf("%s=%s forbids %s", KeyEnv, cfg.Env, key))
		}
	}
	for key, origin := range map[string]string{KeyPublicOrigin: cfg.PublicOrigin, KeyJoinOrigin: cfg.JoinOrigin} {
		u, err := url.Parse(origin)
		if origin != "" && (err != nil || u.Host == "" || u.Path != "") {
			errs = append(errs, fmt.Errorf("%s must be an origin such as https://example.org", key))
		} else if cfg.Env == EnvProd && origin != "" && u.Scheme != schemeHTTPS {
			errs = append(errs, fmt.Errorf("%s=%s requires %s in HTTPS", KeyEnv, EnvProd, key))
		}
	}
	return cfg, errors.Join(errs...)
}
