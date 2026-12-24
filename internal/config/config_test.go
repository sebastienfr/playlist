package config

import (
	"maps"
	"strings"
	"testing"
)

func env(base, extra map[string]string) func(string) string {
	m := maps.Clone(base)
	maps.Copy(m, extra)
	return func(k string) string { return m[k] }
}

var (
	dev = map[string]string{
		KeyEnv: EnvDev, KeyPort: "13580", KeyEmulatorHost: "127.0.0.1:13581", KeyPhotoDir: "var/photos",
		KeySpotifyClientID: "id", KeySpotifyClientSecret: "secret",
	}
	prod = map[string]string{
		KeyEnv: EnvProd, KeyPublicOrigin: "https://playlist.example", KeyPhotoBucket: "photos",
		KeySpotifyClientID: "id", KeySpotifyClientSecret: "secret",
	}
)

func TestLoadDefaults(t *testing.T) {
	c, err := Load(env(dev, nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Address != "127.0.0.1:13580" || c.PublicOrigin != "http://127.0.0.1:13580" || c.JoinOrigin != c.PublicOrigin || c.SecureCookies() {
		t.Errorf("dev config %+v", c)
	}
	c, err = Load(env(prod, nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Address != ":8080" || c.JoinOrigin != "https://playlist.example" || !c.SecureCookies() {
		t.Errorf("prod config %+v", c)
	}
}

func TestLoadOnLAN(t *testing.T) {
	c, err := Load(env(dev, map[string]string{KeyListenHost: "0.0.0.0", KeyJoinOrigin: "http://192.168.1.20:13580"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Address != "0.0.0.0:13580" || c.PublicOrigin != "http://127.0.0.1:13580" || c.JoinOrigin != "http://192.168.1.20:13580" {
		t.Errorf("LAN config %+v", c)
	}
}

func TestLoadRefuses(t *testing.T) {
	tests := []struct {
		name  string
		base  map[string]string
		extra map[string]string
		want  string
	}{
		{"unknown env", dev, map[string]string{KeyEnv: "test"}, KeyEnv},
		{"dev without emulator", dev, map[string]string{KeyEmulatorHost: ""}, KeyEmulatorHost},
		{"dev with a real bucket", dev, map[string]string{KeyPhotoBucket: "photos"}, KeyPhotoBucket},
		{"prod with emulator", prod, map[string]string{KeyEmulatorHost: "x:1"}, KeyEmulatorHost},
		{"prod without origin", prod, map[string]string{KeyPublicOrigin: ""}, KeyPublicOrigin},
		{"prod over http", prod, map[string]string{KeyPublicOrigin: "http://playlist.example"}, "HTTPS"},
		{"origin with a path", prod, map[string]string{KeyPublicOrigin: "https://playlist.example/x"}, KeyPublicOrigin},
		{"missing Spotify secret", prod, map[string]string{KeySpotifyClientSecret: ""}, KeySpotifyClientSecret},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(tt.base, tt.extra))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want mention of %s", err, tt.want)
			}
			if err != nil && strings.Contains(err.Error(), "secret=") {
				t.Error("error shows a secret")
			}
		})
	}
}
