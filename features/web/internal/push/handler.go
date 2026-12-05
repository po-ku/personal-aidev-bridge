package push

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

const (
	vapidPath        = "/api/web/push/vapid-public-key"
	subscriptionsPath = "/api/web/push/subscriptions"
)

// NewHandler serves push configuration and subscription management endpoints.
// When enabled is false, only vapid-public-key reports disabled status.
func NewHandler(store *Store, publicKey string, enabled bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == vapidPath && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			if !enabled {
				_ = json.NewEncoder(w).Encode(map[string]any{"enabled": false})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"enabled":    true,
				"public_key": publicKey,
			})
		case r.URL.Path == subscriptionsPath && r.Method == http.MethodPost:
			if !enabled {
				http.Error(w, "push is disabled", http.StatusServiceUnavailable)
				return
			}
			var sub Subscription
			if err := json.NewDecoder(r.Body).Decode(&sub); err != nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}
			if err := store.Add(sub); err != nil {
				if errors.Is(err, ErrInvalidSubscription) {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				http.Error(w, "failed to save subscription", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(sub)
		case r.URL.Path == subscriptionsPath && r.Method == http.MethodDelete:
			if !enabled {
				http.Error(w, "push is disabled", http.StatusServiceUnavailable)
				return
			}
			var req struct {
				Endpoint string `json:"endpoint"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Endpoint) == "" {
				http.Error(w, "endpoint is required", http.StatusBadRequest)
				return
			}
			if err := store.RemoveByEndpoint(req.Endpoint); err != nil {
				if errors.Is(err, ErrNotFound) {
					http.Error(w, "subscription not found", http.StatusNotFound)
					return
				}
				http.Error(w, "failed to remove subscription", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
}
