// Package app is the composition root: it wires configuration,
// storage, the upstream client and the mirror engine together and
// exposes ways to run the server persistently ("serve") or embedded
// (prefetch/add warm the cache through a loopback listener).
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/ArefShojaei/Rango/internal/config"
	"github.com/ArefShojaei/Rango/internal/domain"
	"github.com/ArefShojaei/Rango/internal/engine"
	"github.com/ArefShojaei/Rango/internal/httpclient"
	"github.com/ArefShojaei/Rango/internal/registry"
	"github.com/ArefShojaei/Rango/internal/storage"
	"github.com/ArefShojaei/Rango/internal/version"
)

// App bundles the wired services of Rango.
type App struct {
	Config  *config.Config
	Logger  *slog.Logger
	Store   *storage.Store
	Engine  *engine.Engine
	handler http.Handler
}

// New builds the object graph from configuration.
func New(cfg *config.Config, log *slog.Logger) (*App, error) {
	if log == nil {
		log = slog.Default()
	}
	store, err := storage.New(cfg.CacheDir())
	if err != nil {
		return nil, fmt.Errorf("init cache dir: %w", err)
	}
	client := httpclient.New(httpclient.Options{
		ResponseHeaderTimeout: cfg.Upstream.Timeout.D(),
		Retries:               cfg.Upstream.Retries,
		UserAgent:             cfg.Upstream.UserAgent,
	})
	regs := registry.Build(cfg.Registries, log)
	eng, err := engine.New(engine.Options{
		Registries:       regs,
		Store:            store,
		Client:           client,
		MetadataTTL:      cfg.Cache.MetadataTTL.D(),
		MaxMetadataBytes: int64(cfg.Cache.MaxMetadataSizeMB) << 20,
		Offline:          cfg.Offline,
		PublicURL:        cfg.Server.PublicURL,
		Logger:           log,
	})
	if err != nil {
		return nil, err
	}
	a := &App{Config: cfg, Logger: log, Store: store, Engine: eng}
	a.handler = withLogging(log, eng)
	return a, nil
}

// Handler returns the logging-wrapped HTTP handler.
func (a *App) Handler() http.Handler { return a.handler }

// Registries exposes the enabled registry definitions.
func (a *App) Registries() []*domain.Registry {
	return registry.Build(a.Config.Registries, a.Logger)
}

// Addr returns the configured listen address.
func (a *App) Addr() string {
	return net.JoinHostPort(a.Config.Server.Host, fmt.Sprint(a.Config.Server.Port))
}

// PublicBase computes the public base URL clients should use; a
// wildcard bind is normalized to 127.0.0.1.
func (a *App) PublicBase() string {
	if a.Config.Server.PublicURL != "" {
		return strings.TrimSuffix(a.Config.Server.PublicURL, "/")
	}
	host := a.Config.Server.Host
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return fmt.Sprintf("http://%s:%d", host, a.Config.Server.Port)
}

// Run serves the mirror until ctx is cancelled (graceful shutdown).
func (a *App) Run(ctx context.Context) error {
	srv := &http.Server{
		Addr:              a.Addr(),
		Handler:           a.handler,
		ReadHeaderTimeout: 15 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		a.Logger.Info("rango listening",
			"addr", a.Addr(),
			"version", version.Version,
			"cache", a.Store.Root(),
			"offline", a.Config.Offline)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// StartEphemeral runs an embedded mirror on a random loopback port.
// Cached metadata is rewritten to PublicBase() — the final serving
// address — so entries warmed through the ephemeral server are valid
// when "rango serve" runs later on the configured port. The returned
// stop function must be called to release the listener.
func (a *App) StartEphemeral(ctx context.Context) (base string, stop func() error, err error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	srv := &http.Server{
		Handler:           a.handler,
		ReadHeaderTimeout: 15 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	go func() {
		_ = srv.Serve(listener)
	}()
	a.Engine.SetPublicURL(a.PublicBase())
	stop = func() error {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return "http://" + listener.Addr().String(), stop, nil
}

// withLogging adds a compact access log around the handler.
func withLogging(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path == "/rango/health" {
			return
		}
		log.Info("request",
			"method", r.Method,
			"path", r.URL.EscapedPath(),
			"status", rec.code,
			"cache", rec.Header().Get("X-Rango-Cache"),
			"duration", time.Since(start).Round(time.Millisecond),
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.code = code
	r.ResponseWriter.WriteHeader(code)
}
