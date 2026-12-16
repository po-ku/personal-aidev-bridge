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
	"strings"
	"syscall"
	"time"

	"github.com/po-ku/personal-aidev-bridge/features/web/internal/auth"
	"github.com/po-ku/personal-aidev-bridge/features/web/internal/config"
	"github.com/po-ku/personal-aidev-bridge/features/web/internal/markdown"
	"github.com/po-ku/personal-aidev-bridge/features/web/internal/push"
	"github.com/po-ku/personal-aidev-bridge/features/web/internal/server"
	"github.com/po-ku/personal-aidev-bridge/features/web/internal/skills"
	"github.com/po-ku/personal-aidev-bridge/features/web/internal/workspaces"
	"github.com/po-ku/personal-aidev-bridge/shared/libs/go/notify"
	"github.com/po-ku/personal-aidev-bridge/shared/libs/go/slacknotify"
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

	pushStore := push.NewStore(cfg.PushSubscriptionsPath)
	vapidPub := strings.TrimSpace(os.Getenv(cfg.VAPIDPublicKeyEnv))
	vapidPriv := strings.TrimSpace(os.Getenv(cfg.VAPIDPrivateKeyEnv))
	pushEnabled := vapidPub != "" && vapidPriv != ""

	var parts notify.FanOut
	if pushEnabled {
		parts = append(parts, push.NewWebPushNotifier(pushStore, vapidPub, vapidPriv, cfg.VAPIDSubject))
		log.Printf("web push enabled")
	} else {
		log.Printf("web push disabled (VAPID keys not set)")
	}

	slackToken := strings.TrimSpace(os.Getenv(cfg.SlackBotTokenEnv))
	slackChannel := strings.TrimSpace(cfg.SlackChannelID)
	slackEnabled := slackToken != "" && slackChannel != ""
	if slackEnabled {
		parts = append(parts, &slacknotify.Notifier{
			Client: &slacknotify.Client{
				Token:  slackToken,
				APIURL: strings.TrimSpace(cfg.SlackAPIURL),
			},
			Store:          slacknotify.NewStore(cfg.SlackThreadsPath),
			Channel:        slackChannel,
			BaseURL:        strings.TrimSpace(cfg.PublicBaseURL),
			MentionUserIDs: append([]string(nil), cfg.SlackMentionUserIDs...),
		})
		log.Printf("slack notify enabled (channel=%s)", slackChannel)
	} else {
		log.Printf("slack notify disabled (token or channel_id not set)")
	}

	var notifier notify.Notifier = notify.NopNotifier{}
	switch len(parts) {
	case 0:
		// keep NopNotifier
	case 1:
		notifier = parts[0]
	default:
		notifier = parts
	}

	wsStore := workspaces.NewStore(cfg.WorkspacesPath)
	wsHandler := workspaces.NewHandler(wsStore)
	mdHandler := markdown.NewHandler(wsStore.Contains)
	pushHandler := push.NewHandler(pushStore, vapidPub, pushEnabled)

	mux := http.NewServeMux()
	mux.Handle("/login", guard.LoginHandler())
	mux.Handle("/api/web/workspaces", guard.Middleware(wsHandler))
	mux.Handle("/api/web/workspaces/", guard.Middleware(wsHandler))
	mux.Handle("/api/web/skills", guard.Middleware(skills.NewHandler()))
	mux.Handle("/api/web/markdown", guard.Middleware(mdHandler))
	mux.Handle("/api/web/markdown/files", guard.Middleware(mdHandler))
	mux.Handle("/api/web/push/vapid-public-key", guard.Middleware(pushHandler))
	mux.Handle("/api/web/push/subscriptions", guard.Middleware(pushHandler))
	mux.Handle("/", guard.Middleware(server.NewHandler(agentdURL, dist, notifier)))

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
