package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/po-ku/personal-aidev-bridge/features/web/internal/auth"
	"github.com/po-ku/personal-aidev-bridge/features/web/internal/config"
	"github.com/po-ku/personal-aidev-bridge/features/web/internal/server"
	"github.com/po-ku/personal-aidev-bridge/features/web/internal/workspaces"
)

func main() {
	cfgPath := flag.String("config", "settings/web.yaml", "path to web config file")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	token := os.Getenv(cfg.AuthTokenEnv)
	guard, err := auth.NewGuard(token)
	if err != nil {
		log.Fatalf("init auth guard (%s): %v", cfg.AuthTokenEnv, err)
	}

	dist, err := distFS()
	if err != nil {
		log.Fatalf("init embedded dist: %v", err)
	}

	agentdURL, err := url.Parse(cfg.AgentdURL)
	if err != nil {
		log.Fatalf("parse agentd_url: %v", err)
	}

	wsHandler := workspaces.NewHandler(workspaces.NewStore(cfg.WorkspacesPath))

	mux := http.NewServeMux()
	mux.Handle("/login", guard.LoginHandler())
	mux.Handle("/api/web/workspaces", guard.Middleware(wsHandler))
	mux.Handle("/api/web/workspaces/", guard.Middleware(wsHandler))
	mux.Handle("/", guard.Middleware(server.NewHandler(agentdURL, dist)))

	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      0, // disabled for long-lived SSE streams
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("web server listening on %s (agentd=%s)", cfg.ListenAddr, cfg.AgentdURL)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil {
			log.Printf("web server exited: %v", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown web server: %v", err)
	}
}
