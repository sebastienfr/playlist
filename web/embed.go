// Package web embeds the built React app.
package web

import (
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/sebastienfr/playlist/internal/httpx"
)

const (
	distDir     = "dist"
	indexFile   = "index.html"
	assetPrefix = "/assets/"
	// Vite puts a content hash in the name of every asset.
	assetCache = "public, max-age=31536000, immutable"
)

//go:embed all:dist
var embedded embed.FS

// Handler serves the app's files, and its page for every other path.
func Handler() (http.Handler, error) {
	dist, err := fs.Sub(embedded, distDir)
	if err != nil {
		return nil, err
	}
	index, err := fs.ReadFile(dist, indexFile)
	if errors.Is(err, fs.ErrNotExist) {
		index = []byte("Run make build/web first.")
	} else if err != nil {
		return nil, err
	}
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		info, err := fs.Stat(dist, name)
		switch {
		case err == nil && !info.IsDir() && name != indexFile:
			if strings.HasPrefix(r.URL.Path, assetPrefix) {
				w.Header().Set(httpx.HeaderCacheControl, assetCache)
			}
			files.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, assetPrefix):
			http.NotFound(w, r)
		default:
			w.Header().Set(httpx.HeaderContentType, httpx.ContentTypeHTML)
			_, _ = w.Write(index)
		}
	}), nil
}
