package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/axsh/arctic-tern/server"
	"github.com/axsh/arctic-tern/shared/libs/go/agentservice"
	"github.com/axsh/arctic-tern/shared/libs/go/logger"

	_ "github.com/axsh/arctic-tern/shared/libs/go/codingagent/claudecode"         // registers "claudecode"
	_ "github.com/po-ku/personal-aidev-bridge/shared/libs/go/codingagent/cursor" // registers "cursor"

	"github.com/po-ku/personal-aidev-bridge/features/agentd/internal/discard"
	"github.com/po-ku/personal-aidev-bridge/features/agentd/internal/front"
	"github.com/po-ku/personal-aidev-bridge/features/agentd/internal/history"
)

func main() {
	cfgPath := flag.String("config", "settings/agentd.yaml", "path to arctic-tern config file")
	listen := flag.String("listen", "127.0.0.1:8787", "public listen address")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	appLog := logger.NewDefault(logger.LevelInfo)
	store := agentservice.NewWorkspaceSessionStore()

	srv, err := server.New(
		server.WithConfigPath(*cfgPath),
		server.WithSessionStore(store),
		server.WithLogger(appLog),
	)
	if err != nil {
		log.Fatalf("create server: %v", err)
	}

	if err := srv.Launch(ctx); err != nil {
		log.Fatalf("launch server: %v", err)
	}

	internalURL := "http://127.0.0.1:" + strconv.Itoa(srv.AgentService().Port())
	handler := discard.Wrap(
		history.Wrap(front.Proxy(internalURL), store, appLog),
		srv.AgentService(),
		store,
		appLog,
	)

	httpSrv := &http.Server{
		Addr:              *listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		appLog.Info("agentd front listening", "addr", *listen, "internal", internalURL)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil {
			appLog.Error("front listener exited", "error", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		appLog.Error("shutdown front listener", "error", err)
	}
	if err := srv.Shutdown(shutdownCtx); err != nil {
		appLog.Error("shutdown arctic-tern server", "error", err)
	}
}
