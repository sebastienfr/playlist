// Command server runs the party game: API, live updates and the web app.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cloud.google.com/go/storage"

	"github.com/sebastienfr/playlist/internal/api"
	"github.com/sebastienfr/playlist/internal/auth"
	"github.com/sebastienfr/playlist/internal/config"
	"github.com/sebastienfr/playlist/internal/firestoreclient"
	"github.com/sebastienfr/playlist/internal/httpx"
	"github.com/sebastienfr/playlist/internal/live"
	"github.com/sebastienfr/playlist/internal/lyrics"
	"github.com/sebastienfr/playlist/internal/photo"
	"github.com/sebastienfr/playlist/internal/spotify"
	"github.com/sebastienfr/playlist/internal/store"
	"github.com/sebastienfr/playlist/web"
)

const (
	readHeaderTimeout = 10 * time.Second
	bodyTimeout       = 30 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 8 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := firestoreclient.New(ctx, cfg.Project, config.Database)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	hasher, err := auth.NewHasher(auth.DefaultParams)
	if err != nil {
		return err
	}
	photos, err := photoStore(ctx, cfg)
	if err != nil {
		return err
	}
	pages, err := web.Handler()
	if err != nil {
		return err
	}

	authSvc := auth.NewService(auth.NewStore(db), hasher, time.Now, cfg.SecureCookies(), logger)
	games := store.New(db, time.Now)
	service := &api.API{
		Auth: authSvc, Store: games, Hub: live.NewHub(games.Watch, logger), Photos: photos,
		Spotify: spotify.New(spotify.Config{
			ClientID: cfg.SpotifyClientID, ClientSecret: cfg.SpotifyClientSecret, RedirectURI: cfg.PublicOrigin + api.CallbackPath,
		}, spotify.NewTokenStore(db)),
		Lyrics: lyrics.New(""),
		Logger: logger, JoinOrigin: cfg.JoinOrigin, SecureCookies: cfg.SecureCookies(), Stopping: ctx.Done(),
	}
	mux := http.NewServeMux()
	authSvc.Register(mux)
	service.Register(mux)
	mux.Handle("/", pages)

	srv := &http.Server{
		Addr:              cfg.Address,
		Handler:           httpx.AccessLog(logger, httpx.LimitBody(bodyTimeout, httpx.SecurityHeaders(cfg.SecureCookies(), http.NewCrossOriginProtection().Handler(mux)))),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
	failed := make(chan error, 1)
	go func() {
		logger.Info("listening", slog.String("env", cfg.Env), slog.String("address", cfg.Address), slog.String("open", cfg.PublicOrigin), slog.String("join", cfg.JoinOrigin))
		failed <- srv.ListenAndServe()
	}()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func photoStore(ctx context.Context, cfg config.Config) (photo.Store, error) {
	if cfg.Env == config.EnvDev {
		return photo.NewDir(cfg.PhotoDir)
	}
	client, err := storage.NewClient(ctx)
	if err != nil {
		return nil, err
	}
	return photo.NewBucket(client, cfg.PhotoBucket), nil
}
